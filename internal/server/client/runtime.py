"""Local hardware checks and RAM-only installer handoff. No listening socket."""
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
from urllib.request import urlopen


def read(*args):
    return json.loads(subprocess.check_output(args, text=True, timeout=10))


def inventory():
    tree = read("lsblk", "--json", "--tree", "--bytes", "-o",
                "NAME,PATH,TYPE,SIZE,RO,MOUNTPOINTS,MODEL,SERIAL,WWN,MAJ:MIN")
    links = read("ip", "-j", "addr", "show")
    return devices(tree, links)


def devices(tree, links):
    def busy(item):
        return (any(item.get("mountpoints") or []) or item.get("type") not in ("disk", "part")
                or any(busy(part) for part in item.get("children", [])))

    disks = {}
    for d in tree["blockdevices"]:
        path = d["path"]
        if (d["type"] != "disk" or d["ro"] or not d["size"] or busy(d)
                or not re.fullmatch(r"/dev/(sd[a-z]+|vd[a-z]+|nvme\d+n\d+|mmcblk\d+)", path)):
            continue
        model = (d.get("model") or "").strip()
        disks[path] = (f"{path}   ·   {int(d['size']) / 2**30:.1f} GiB   {model}",
                       d.get("serial"), d.get("wwn"), d.get("maj:min"), d["size"])
    nics = {}
    for link in links:
        mac = link.get("address", "").lower()
        if link.get("link_type") != "ether" or not re.fullmatch(r"(?:[a-f0-9]{2}:){5}[a-f0-9]{2}", mac):
            continue
        ip = next((a["local"] for a in link.get("addr_info", []) if a["family"] == "inet"), "")
        nics[mac] = (link["ifname"], ip, link.get("operstate", ""))
    return disks, dict(sorted(nics.items(), key=lambda pair: not bool(pair[1][1])))


def still_present(snapshot, disk, mac):
    disks, nics = inventory()
    return (disk in disks and disks[disk] == snapshot.get(disk)
            and (not mac or mac.lower() in nics))


def pad(stream, block=4):
    stream.write(bytes(-stream.tell() % block))


def cpio_header(stream, name, size):
    # Linux newc, for the additional /proxmox.iso initramfs member.
    if not 0 <= size <= 0xffffffff:
        raise ValueError("cpio size")
    pad(stream)
    filename = name.encode("ascii") + b"\0"
    fields = (1, 0o100600, 0, 0, 1, 0, size, 0, 0, 0, 0, len(filename), 0)
    stream.write(b"070701" + b"".join(b"%08x" % x for x in fields) + filename)
    pad(stream)


def transfer(url, stream, progress, iso=False):
    with urlopen(url, timeout=90) as response:
        length = int(response.headers["Content-Length"])
        if length <= 0 or length > os.statvfs(stream.name).f_bavail * os.statvfs(stream.name).f_frsize:
            raise OSError("RAM")
        if iso:
            cpio_header(stream, "proxmox.iso", length)
        count = 0
        while chunk := response.read(1024 * 1024):
            stream.write(chunk)
            count += len(chunk)
            progress(count, length)
        if count != length:
            raise OSError("incomplete transfer")
        if iso:
            cpio_header(stream, "TRAILER!!!", 0)
            pad(stream, 512)


def handoff(spec, step, progress, verify):
    # Use the same kernel, command line and initrd as the iPXE text path.
    with tempfile.TemporaryDirectory(dir="/root") as tmp:
        kernel, initrd = Path(tmp) / "kernel", Path(tmp) / "initrd"
        for key, path in (("kernel", kernel), ("initrd", initrd), ("iso", initrd)):
            if not spec.get(key):
                continue
            step(key)
            with path.open("ab") as output:
                transfer(spec[key], output, progress, key == "iso")
        verify()
        step("kexec")
        subprocess.run(["kexec", "-l", str(kernel), "--initrd=" + str(initrd),
                        "--append=" + spec["args"]], check=True, capture_output=True)
        try:
            verify()
            subprocess.run(["kexec", "-e"], check=True, capture_output=True)
        finally:
            subprocess.run(["kexec", "-u"], capture_output=True)
