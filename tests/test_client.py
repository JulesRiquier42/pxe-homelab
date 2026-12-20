"""Diskless client tests. Never call kexec or access actual block devices."""
import io
import sys
import unittest
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "internal/server/client"))
import runtime


class ClientTests(unittest.TestCase):
    def test_inventory(self):
        disk = dict(type="disk", ro=False, size=2**30, path="/dev/sda", serial="demo")
        mounted = dict(type="part", mountpoints=["/mnt/data"])
        tree = {"blockdevices": [
            disk, dict(disk, path="/dev/sdb", ro=True),
            dict(disk, path="/dev/sdc", children=[mounted]),
            dict(disk, path="/dev/sdd", children=[dict(mounted, type="crypt", mountpoints=[])]),
            dict(disk, path="/dev/loop0"), dict(disk, path="/dev/mmcblk0", size=0)]}
        links = [dict(link_type="loopback"), dict(link_type="ether", address="02:00:00:00:00:01",
                 ifname="eth0", addr_info=[dict(family="inet", local="192.0.2.3")])]
        disks, nics = runtime.devices(tree, links)
        self.assertEqual(list(disks), ["/dev/sda"])
        self.assertEqual(nics["02:00:00:00:00:01"][1], "192.0.2.3")
        with patch.object(runtime, "inventory", return_value=(disks, nics)):
            self.assertTrue(runtime.still_present(disks, "/dev/sda", "02:00:00:00:00:01"))
            self.assertFalse(runtime.still_present(disks, "/dev/sda", "02:00:00:00:00:02"))
            self.assertFalse(runtime.still_present({"/dev/sda": ("different",)}, "/dev/sda", ""))

    def test_proxmox_cpio(self):
        stream = io.BytesIO()
        stream.write(b"initrd")
        runtime.cpio_header(stream, "proxmox.iso", 3)
        stream.write(b"iso")
        runtime.cpio_header(stream, "TRAILER!!!", 0)
        runtime.pad(stream, 512)
        data = stream.getvalue()
        self.assertEqual(len(data) % 512, 0)
        self.assertEqual(data[8:14], b"070701")
        self.assertEqual(int(data[8+54:8+62], 16), 3)
        self.assertEqual(data[118:130], b"proxmox.iso\0")
        self.assertEqual(data[132:135], b"iso")
        self.assertIn(b"TRAILER!!!\0", data)
        with self.assertRaises(ValueError):
            runtime.cpio_header(stream, "invalid", 2**32)

    def test_handoff_rechecks_before_execution(self):
        spec = dict(kernel="a", initrd="b", args="ip=dhcp test;a=b", iso="c")
        with patch("runtime.tempfile.TemporaryDirectory") as tmp, \
                patch("runtime.transfer") as transfer, patch("runtime.subprocess.run") as run, \
                patch("pathlib.Path.open"), patch("runtime.os.statvfs"):
            tmp.return_value.__enter__.return_value = "/fake"
            verify = unittest.mock.Mock(side_effect=[None, RuntimeError("changed")])
            with self.assertRaises(RuntimeError):
                runtime.handoff(spec, lambda key: None, lambda n, total: None, verify)
            self.assertEqual(transfer.call_count, 3)
            self.assertEqual(run.call_args_list[0].args[0][-1], "--append=" + spec["args"])
            self.assertEqual([x.args[0][1] for x in run.call_args_list], ["-l", "-u"])
