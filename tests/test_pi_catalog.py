"""Exercise the native Pi selection prompts without a Pi, network or disk."""
import io
import runpy
import unittest
from contextlib import redirect_stdout
from pathlib import Path
from unittest.mock import mock_open, patch

SCRIPT = Path(__file__).resolve().parents[1] / "internal/server/pi/pxe-pi.py"
with patch("builtins.open", mock_open(read_data="http://pxe.example.test")):
    client = runpy.run_path(str(SCRIPT))
    choose_image = client["choose_image"]

REMOTE = {"name": "Pi OS", "version": "2", "local": False, "sha256": "a" * 64}
LOCAL = {"name": "Pi OS", "version": "1", "local": True, "sha256": "b" * 64}


class PiCatalogTests(unittest.TestCase):
    def choose(self, *answers):
        with patch("builtins.input", side_effect=answers), redirect_stdout(io.StringIO()):
            return choose_image([LOCAL, REMOTE], "CODE")

    def test_enter_declines_then_cached_image_needs_no_download(self):
        self.assertEqual(self.choose("2", "", "1"), (LOCAL, ""))

    def test_explicit_approval_is_specific_to_the_selected_image(self):
        self.assertEqual(self.choose("2", "oui"), (REMOTE, REMOTE["sha256"]))

    def test_cancel_does_not_authorize_download(self):
        self.assertEqual(self.choose("2", "non", ""), (None, ""))

    def test_reload_uses_the_same_code(self):
        with patch.dict(choose_image.__globals__, {"request": self.reload}):
            self.assertEqual(self.choose("R", "1"), (LOCAL, ""))

    def test_select_english_and_decline_by_default(self):
        with patch("builtins.input", side_effect=["2"]):
            self.assertEqual(client["choose_language"](), "en")
        with patch.dict(choose_image.__globals__, {"LANGUAGE": "en"}):
            self.assertEqual(self.choose("2", "", "1"), (LOCAL, ""))
            self.assertEqual(self.choose("2", "yes"), (REMOTE, REMOTE["sha256"]))

    def test_disk_choice_excludes_mounted_devices(self):
        available = [("/dev/sda", "1T", True), ("/dev/mmcblk0", "16G", False)]
        with patch.dict(choose_image.__globals__, {"disks": lambda: available}), redirect_stdout(io.StringIO()):
            with patch("builtins.input", side_effect=["/dev/sda", "1"]):
                self.assertEqual(client["choose_disk"](), "/dev/mmcblk0")
            with patch("builtins.input", return_value=""):
                self.assertIsNone(client["choose_disk"]())

    def install(self, **overrides):
        stages = []
        recipe = {"disk": "/dev/mmcblk0"}
        replies = {"/pi/open": {"kind": "job", "id": "job"}, "/pi/job/job": {"status": "ready"},
                   "/pi/recipe/job": recipe}
        fakes = dict(request=lambda path, data=None: replies[path], write_image=lambda *args: None,
                     configure=lambda *args: None, disks=lambda: [("/dev/mmcblk0", "16G", False)],
                     report=lambda job, stage: stages.append(stage))
        fakes.update(overrides)
        answers = ["1", "CODE", "ERASE /dev/mmcblk0"]
        with patch.dict(client["main"].__globals__, fakes), patch("os.sync", create=True), \
                patch("builtins.input", side_effect=answers), redirect_stdout(io.StringIO()):
            try:
                client["main"]()
            except BaseException as error:
                return stages, error
        return stages, None

    def test_installation_reports_its_outcome(self):
        self.assertEqual(self.install(), (["start", "finish"], None))
        for error in (RuntimeError("SHA-256 mismatch"), KeyboardInterrupt()):
            def fail(*args):
                raise error
            self.assertEqual(self.install(write_image=fail), (["start", "failed"], error))
            self.assertEqual(self.install(configure=fail), (["start", "failed"], error))

    def test_unreachable_server_keeps_the_original_error(self):
        error = RuntimeError("disk error")

        def fail(*args):
            raise error

        def report(job, stage):
            if stage == "failed":
                raise OSError("unreachable")
        self.assertIs(self.install(write_image=fail, report=report)[1], error)

    def reload(self, path, data):
        self.assertEqual((path, data), ("/pi/open", {"code": "CODE"}))
        return {"releases": [LOCAL]}


if __name__ == "__main__":
    unittest.main()
