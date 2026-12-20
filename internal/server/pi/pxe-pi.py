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

LANGUAGE = "fr"


def text(fr, en):
    return en if LANGUAGE == "en" else fr


def choose_language():
    while True:
        choice = prompt("[1] Français   [2] English", "1").lower()
        if choice in ("1", "fr"):
            return "fr"
        if choice in ("2", "en"):
            return "en"


def request(path, data=None):
    body = json.dumps(data).encode() if data is not None else None
    req = urllib.request.Request(BASE + path, data=body,
                                 headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=60) as res:
            return json.load(res)
    except urllib.error.HTTPError as err:
        try:
            data = json.load(err)
            raise RuntimeError(data.get(text("error", "errorEn")) or data.get("error") or str(err)) from err
        except ValueError:
            raise RuntimeError(str(err)) from err

def report(job, stage):
    with urllib.request.urlopen(BASE + "/report/" + job + "/" + stage, timeout=15) as result:
        result.read()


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
        if recipe["os"] in ("raspios", "raspios-desktop"):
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
                    match = ("[ethernet]\nmac-address=" + recipe["mac"] + "\n"
                             if recipe.get("mac") else "interface-name=eth0\n")
                    with open(path, "w", encoding="utf-8") as f:
                        f.write("[connection]\nid=pxe-lan\ntype=ethernet\nautoconnect-priority=100\n" + match +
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
            if recipe.get("mac"):
                network["ethernets"]["eth0"]["match"] = {"macaddress": recipe["mac"]}
            with open(boot + "/network-config", "w", encoding="utf-8") as f:
                json.dump(network, f)
    finally:
        subprocess.run(["umount", boot], check=True)

def write_image(disk, recipe, progress=None):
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
                        raise IOError(text("Écriture interrompue", "Write interrupted"))
                    view = view[n:]
            total += len(chunk)
            mib = total // (1024 * 1024)
            if mib - reported >= 64:
                request("/pi/progress/" + recipe["id"] + "?mib=" + str(mib))
                reported = mib
            if progress:
                progress(total, int(source.headers.get("Content-Length", 0)))
                continue
            print(text("\rImage reçue · %d Mio", "\rImage received · %d MiB") % mib, end="", flush=True)
        os.fsync(target.fileno())
    print()
    if not decoder.eof or digest.hexdigest() != recipe["sha256"]:
        raise RuntimeError(text("Image incomplète ou SHA256 incorrect. Le disque doit être réinstallé.", "Incomplete image or SHA-256 mismatch. Reinstall the disk before booting."))

def choose_image(releases, code):
    while True:
        if not releases:
            print(text("Aucune image disponible pour le moment.", "No images available yet."))
        for i, image in enumerate(releases, 1):
            status = text("En cache", "Cached") if image["local"] else text("Téléchargement requis", "Download required")
            if image.get("busy") and not image["local"]:
                status = text("Préparation en cours", "Preparing")
            name = text(image["name"], "Ubuntu Server for Pi") if image.get("os") == "ubuntu-pi" else image["name"]
            print(f"{i}. {name} {image['version']} · {status}")
        choice = prompt(text("Numéro de l’image, R pour recharger le catalogue, Entrée pour annuler", "Image number, R to reload the catalog, Enter to cancel"))
        if choice.lower() == "r":
            releases = request("/pi/open", {"code": code})["releases"]
            continue
        if not choice:
            return None, ""
        if not choice.isdigit() or not 1 <= int(choice) <= len(releases):
            print(text("Image invalide.", "Invalid image."))
            continue
        selected = releases[int(choice) - 1]
        if selected["local"]:
            return selected, ""
        if selected.get("busy"):
            print(text("Préparation en cours. Recharge le catalogue dans un instant.", "Preparation in progress. Reload the catalog shortly."))
            continue
        confirm = text("Télécharger cette image sur le serveur à la validation ? (oui/non)",
                       "Download this image on the server when you submit? (yes/no)")
        if prompt(confirm, text("non", "no")).lower() == text("oui", "yes"):
            return selected, selected["sha256"]

def choose_disk():
    available = [item for item in disks() if not item[2]]
    if not available:
        raise ValueError(text("Aucun disque disponible.", "No unmounted disks available."))
    print(text("Disques disponibles", "Available disks"))
    for i, (path, size, _) in enumerate(available, 1):
        print(f"  [{i}] {path}  {size}")
    while True:
        value = prompt(text("Numéro du disque ou chemin, Entrée pour annuler",
                            "Disk number or path, Enter to cancel"))
        if not value:
            return None
        if value.isdecimal() and 1 <= int(value) <= len(available):
            return available[int(value) - 1][0]
        if any(path == value for path, _, _ in available):
            return value
        print(text("Disque invalide", "Invalid disk"))


def main():
    global LANGUAGE
    print("\033[40;97m\033[2J\033[H\033[1;36mPXE HOMELAB / Raspberry Pi 5\033[0;40;97m")
    LANGUAGE = choose_language()
    code = prompt(text("Code de la console d’administration", "Code from the admin console"))
    result = request("/pi/open", {"code": code})
    if result.get("kind") == "job":
        job = result["id"]
    else:
        selected, download_sha = choose_image(result["releases"], code)
        if selected is None:
            print(text("Installation annulée.", "Installation cancelled."))
            return
        disk = choose_disk()
        if disk is None:
            print(text("Installation annulée.", "Installation cancelled."))
            return
        print(text("Disque cible", "Target disk"), disk)
        host = prompt("Hostname", "node")
        domain = prompt(text("Domaine", "Domain"), "home.arpa")
        user = prompt(text("Utilisateur", "User"), "admin")
        password = getpass.getpass(text("Mot de passe système (12 caractères minimum) : ", "System password (at least 12 characters) "))
        cidr = prompt(text("IPv4/préfixe, vide pour DHCP", "IPv4/prefix, leave blank for DHCP"))
        gateway = prompt(text("Passerelle", "Gateway")) if cidr else ""
        dns = prompt("DNS") if cidr else ""
        if prompt(text("Toutes les données de ce disque seront effacées. Saisir ERASE", "All data on this disk will be erased. Type ERASE")) != "ERASE":
            raise ValueError(text("Installation annulée", "Installation cancelled"))
        result = request("/pi/plan", {"code": code, "download_sha256": download_sha,
            "plan": {"release": selected["id"],
            "host": host, "domain": domain, "user": user, "password": password, "disk": disk,
            "cidr": cidr, "gateway": gateway, "dns": dns, "mac": "", "email": "", "confirm": "ERASE"}})
        password = None
        job = result["id"]
    while True:
        result = request("/pi/job/" + job)
        if "download_mib" in result:
            print(text("Téléchargement sur le serveur · %d Mio", "Server download · %d MiB") % result["download_mib"])
        else:
            labels = {"preparing": text("Préparation en cours", "Preparing"),
                      "started": text("Installation démarrée", "Installation started"),
                      "failed": text("Échec", "Failed"), "ready": text("Prêt", "Ready")}
            print(labels.get(result["status"], result["status"]))
        if result["status"] == "failed":
            raise RuntimeError(result.get(text("error", "errorEn")) or text("Préparation échouée", "Preparation failed"))
        if result["status"] in ("ready", "started"):
            break
        time.sleep(4)
    recipe = request("/pi/recipe/" + job)
    disk = recipe["disk"]
    if not re.fullmatch(r"/dev/(sd[a-z]+|vd[a-z]+|nvme[0-9]+n[0-9]+|mmcblk[0-9]+)", disk):
        raise ValueError(text("Disque invalide", "Invalid disk"))
    if not any(path == disk and not mounted for path, _, mounted in disks()):
        raise ValueError(text("Disque absent ou monté", "Disk missing or mounted"))
    if prompt(text("Confirmer l’effacement en saisissant ERASE ", "Confirm by typing ERASE ") + disk) != "ERASE " + disk:
        raise ValueError(text("Installation annulée", "Installation cancelled"))
    report(job, "start")
    try:
        write_image(disk, recipe)
        configure(disk, recipe)
        os.sync()
    except BaseException:
        # Also covers Ctrl+C. Keep the original error if the server is unreachable.
        try:
            report(job, "failed")
        except OSError:
            pass
        raise
    report(job, "finish")
    print(text("Installation terminée. Éteindre et démarrer depuis le disque installé.", "Installation complete. Power off and boot from the installed disk."))

if __name__ == "__main__":
    try:
        main()
    except (KeyboardInterrupt, EOFError):
        print(text("Interruption. Vérifie le disque avant de démarrer.",
                   "Interrupted. Check the target disk before booting."))
        sys.exit(1)
    except Exception as error:
        print(text("\nErreur", "\nError"), error)
        sys.exit(1)
    finally:
        print("\033[0m", end="", flush=True)
