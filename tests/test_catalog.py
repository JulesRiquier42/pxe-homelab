"""Client filtering operates entirely on the catalog already in RAM."""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "internal/server/client"))
from catalog import groups


class SearchTests(unittest.TestCase):
    def setUp(self):
        base = dict(os="ubuntu", name="Ubuntu Server", version="24.04.9", arch="amd64", local=True)
        self.releases = [
            base, dict(base, version="24.04.10", local=False),
            dict(base, arch="arm64", local=False),
            dict(base, os="ubuntu-pi", name="Ubuntu Server pour Pi", arch="arm64", format="raw-xz"),
            dict(base, os="pbs", name="Proxmox Backup Server", version="4.1-1"),
        ]

    def test_keywords_versions_and_short_names(self):
        result = groups(self.releases, "amd64", "X86_64  24.04 LTS  ubUNTU")
        self.assertEqual(list(result), [("ubuntu", "amd64")])
        self.assertEqual([r["version"] for r in result["ubuntu", "amd64"]], ["24.04.10", "24.04.9"])
        self.assertEqual(list(groups(self.releases, "amd64", "pbs")), [("pbs", "amd64")])
        self.assertFalse(groups(self.releases, "amd64", "Ubuntu 18.04"))

    def test_filters_apply_before_grouping(self):
        cached = groups(self.releases, "amd64", "ubuntu", availability="local")
        self.assertEqual(cached["ubuntu", "amd64"], [self.releases[0]])
        remote = groups(self.releases, "amd64", "ubuntu", "all", "remote")
        self.assertEqual(len(remote), 2)
        self.assertEqual(remote["ubuntu", "amd64"], [self.releases[1]])

    def test_pi_and_arm_uefi_are_distinct(self):
        self.assertEqual(list(groups(self.releases, "arm64")), [("ubuntu", "arm64")])
        self.assertEqual(list(groups(self.releases, "pi5", "for pi")), [("ubuntu-pi", "arm64")])
        self.assertEqual(len(groups(self.releases, "amd64", "aarch64", "arm64")), 2)
        self.assertEqual(len(groups(self.releases, "pi5", "ubuntu", "all")), 3)
