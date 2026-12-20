#!/usr/bin/env python3
"""Native Raspberry Pi network-boot installer console."""
import getpass
import hashlib
import json
import lzma
import os
import re
import subprocess
import sys
import time
import urllib.request

BASE = open("/etc/pxe-base", encoding="utf-8").read().strip()

def request(path, data=None):
    body = json.dumps(data).encode() if data is not None else None
    req = urllib.request.Request(BASE + path, data=body,
                                 headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=60) as res:
            return json.load(res)
    except urllib.error.HTTPError as err:
        try:
            raise RuntimeError(json.load(err).get("error", str(err))) from err
        except ValueError:
            raise RuntimeError(str(err)) from err

def run(*args):
    return subprocess.run(args, check=True, text=True, capture_output=True).stdout

def prompt(label, default=""):
    value = input(label + (" [" + default + "]" if default else "") + " : ").strip()
    return value or default

def disks():
    data = json.loads(run("lsblk", "-J", "-o", "PATH,TYPE,SIZE,MOUNTPOINTS"))
    result = []
    def mounted(item):
        return any(item.get("mountpoints") or []) or any(mounted(c) for c in item.get("children", []))
    for item in data["blockdevices"]:
        if item["type"] == "disk":
            result.append((item["path"], item["size"], mounted(item)))
    return result

def partition(disk, number):
    return disk + ("p" if disk[-1].isdigit() else "") + str(number)

def configure(disk, recipe):
    boot, root = "/mnt/pxe-boot", "/mnt/pxe-root"
    os.makedirs(boot, exist_ok=True)
    os.makedirs(root, exist_ok=True)
    subprocess.run(["partprobe", disk], check=True)
    for _ in range(20):
        if os.path.exists(partition(disk, 2)):
            break
        time.sleep(1)
    subprocess.run(["mount", partition(disk, 1), boot], check=True)
    try:
        if recipe["os"] == "raspios":
            with open(boot + "/userconf.txt", "w", encoding="utf-8") as f:
                f.write(recipe["user"] + ":" + recipe["hash"] + "\n")
            open(boot + "/ssh", "a").close()
            subprocess.run(["mount", partition(disk, 2), root], check=True)
            try:
                with open(root + "/etc/hostname", "w", encoding="utf-8") as f:
                    f.write(recipe["host"] + "\n")
                hosts = root + "/etc/hosts"
                if os.path.exists(hosts):
                    text = open(hosts, encoding="utf-8").read()
                    text = re.sub(r"(?m)^127\.0\.1\.1.*$", "127.0.1.1 " + recipe["host"], text)
                    with open(hosts, "w", encoding="utf-8") as f:
                        f.write(text)
                if recipe.get("cidr"):
                    directory = root + "/etc/NetworkManager/system-connections"
                    os.makedirs(directory, exist_ok=True)
                    path = directory + "/pxe-lan.nmconnection"
                    with open(path, "w", encoding="utf-8") as f:
                        f.write("[connection]\nid=pxe-lan\ntype=ethernet\ninterface-name=eth0\nautoconnect-priority=100\n"
                                "[ipv4]\nmethod=manual\naddress1=" + recipe["cidr"] + "," + recipe["gateway"] +
                                "\ndns=" + recipe["dns"] + ";\n[ipv6]\nmethod=auto\n")
                    os.chmod(path, 0o600)
            finally:
                subprocess.run(["umount", root], check=True)
        else:
            config = {"hostname": recipe["host"], "fqdn": recipe["host"] + "." + recipe["domain"],
                      "ssh_pwauth": True, "users": [{"name": recipe["user"], "groups": ["sudo"],
                      "shell": "/bin/bash", "sudo": "ALL=(ALL) ALL", "lock_passwd": False,
                      "passwd": recipe["hash"]}]}
            with open(boot + "/user-data", "w", encoding="utf-8") as f:
                f.write("#cloud-config\n" + json.dumps(config) + "\n")
            with open(boot + "/meta-data", "w", encoding="utf-8") as f:
                f.write("instance-id: " + recipe["id"] + "\nlocal-hostname: " + recipe["host"] + "\n")
            network = {"version": 2, "ethernets": {"eth0": {"dhcp4": True}}}
            if recipe.get("cidr"):
                network["ethernets"]["eth0"] = {"addresses": [recipe["cidr"]],
                    "routes": [{"to": "default", "via": recipe["gateway"]}],
                    "nameservers": {"addresses": [recipe["dns"]]}}
            with open(boot + "/network-config", "w", encoding="utf-8") as f:
                json.dump(network, f)
    finally:
        subprocess.run(["umount", boot], check=True)

def write_image(disk, recipe):
    digest = hashlib.sha256()
    decoder = lzma.LZMADecompressor()
    total = 0
    reported = 0
    with urllib.request.urlopen(recipe["image"], timeout=120) as source, open(disk, "wb", buffering=0) as target:
        while True:
            chunk = source.read(1024 * 1024)
            if not chunk:
                break
            digest.update(chunk)
            decoded = decoder.decompress(chunk)
            if decoded:
                view = memoryview(decoded)
                while view:
                    n = target.write(view)
                    if not n:
                        raise IOError("Écriture interrompue")
                    view = view[n:]
            total += len(chunk)
            mib = total // (1024 * 1024)
            if mib - reported >= 64:
                request("/pi/progress/" + recipe["id"] + "?mib=" + str(mib))
                reported = mib
            print("\rImage reçue : %d Mio" % (total // (1024 * 1024)), end="", flush=True)
        os.fsync(target.fileno())
    print()
    if not decoder.eof or digest.hexdigest() != recipe["sha256"]:
        raise RuntimeError("Image incomplète ou SHA256 incorrect. Le disque doit être réinstallé.")

def choose_image(releases, code):
    while True:
        if not releases:
            print("Aucune image disponible pour le moment.")
        for i, image in enumerate(releases, 1):
            status = "En cache" if image["local"] else "Téléchargement requis"
            if image.get("busy") and not image["local"]:
                status = "Préparation en cours"
            print(f"{i}. {image['name']} {image['version']} · {status}")
        choice = prompt("Numéro de l’image, R pour recharger le catalogue, Entrée pour annuler")
        if choice.lower() == "r":
            releases = request("/pi/open", {"code": code})["releases"]
            continue
        if not choice:
            return None, ""
        if not choice.isdigit() or not 1 <= int(choice) <= len(releases):
            print("Image invalide.")
            continue
        selected = releases[int(choice) - 1]
        if selected["local"]:
            return selected, ""
        if selected.get("busy"):
            print("Préparation en cours. Recharge le catalogue dans un instant.")
            continue
        if prompt("Télécharger cette image sur le serveur à la validation ? (oui/non)", "non").lower() == "oui":
            return selected, selected["sha256"]

def main():
    print("\033[2J\033[H\033[1;36mPXE HOMELAB / Raspberry Pi 5\033[0m")
    code = prompt("Code de la console d’administration")
    result = request("/pi/open", {"code": code})
    if result.get("kind") == "job":
        job = result["id"]
    else:
        selected, download_sha = choose_image(result["releases"], code)
        if selected is None:
            print("Installation annulée.")
            return
        print("Disques disponibles")
        for path, size, mounted in disks():
            print("  %s  %s  %s" % (path, size, "monté" if mounted else ""))
        disk = prompt("Disque cible")
        host = prompt("Hostname", "node")
        domain = prompt("Domaine", "home.arpa")
        user = prompt("Utilisateur", "admin")
        password = getpass.getpass("Mot de passe système (12 caractères minimum) : ")
        cidr = prompt("IPv4/préfixe, vide pour DHCP")
        gateway = prompt("Passerelle") if cidr else ""
        dns = prompt("DNS") if cidr else ""
        if prompt("Toutes les données de ce disque seront effacées. Saisir ERASE") != "ERASE":
            raise ValueError("Installation annulée")
        result = request("/pi/plan", {"code": code, "download_sha256": download_sha,
            "plan": {"release": selected["id"],
            "host": host, "domain": domain, "user": user, "password": password, "disk": disk,
            "cidr": cidr, "gateway": gateway, "dns": dns, "mac": "", "email": "", "confirm": "ERASE"}})
        password = None
        job = result["id"]
    while True:
        result = request("/pi/job/" + job)
        if "download_mib" in result:
            print(f"Téléchargement sur le serveur · {result['download_mib']} Mio")
        else:
            print("État :", result["status"])
        if result["status"] == "failed":
            raise RuntimeError(result.get("error", "Préparation échouée"))
        if result["status"] in ("ready", "started"):
            break
        time.sleep(4)
    recipe = request("/pi/recipe/" + job)
    disk = recipe["disk"]
    if not re.fullmatch(r"/dev/(sd[a-z]+|vd[a-z]+|nvme[0-9]+n[0-9]+|mmcblk[0-9]+)", disk):
        raise ValueError("Disque invalide")
    if not any(path == disk and not mounted for path, _, mounted in disks()):
        raise ValueError("Disque absent ou monté")
    if prompt("Confirmer l’effacement en saisissant ERASE " + disk) != "ERASE " + disk:
        raise ValueError("Installation annulée")
    request("/report/" + job + "/start")
    write_image(disk, recipe)
    configure(disk, recipe)
    os.sync()
    request("/report/" + job + "/finish")
    print("Installation terminée. Éteindre et démarrer depuis le disque installé.")

if __name__ == "__main__":
    try:
        main()
    except Exception as error:
        print("\nErreur :", error)
        sys.exit(1)
