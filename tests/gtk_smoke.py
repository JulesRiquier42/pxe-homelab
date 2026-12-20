"""Run with xvfb-run. Use simulated hardware and stop before installation."""
from pathlib import Path
import sys
import time
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "internal/server/client"))
from gui import Console, Gtk, GLib


class Fake:
    BASE = "http://pxe.example.test"
    requests = []

    def text(self, fr, en):
        return fr if self.LANGUAGE == "fr" else en

    def request(self, path, data=None):
        self.requests.append((path, data))
        if path.endswith("/open"):
            return {"kind": "config", "releases": [
                dict(os="debian", id="demo", name="Debian", arch="amd64", version="13",
                     sha256="d" * 64, local=False)]}
        if path.endswith("/plan"):
            return {"id": "test"}
        if path.endswith("/job/test"):
            return dict(name="Debian", os="debian", version="13", status="ready", host="node",
                        disk="/dev/vda", mac="02:00:00:00:00:01")
        raise AssertionError(path)


def settle():
    end = time.monotonic() + 5
    while ui.busy or Gtk.events_pending():
        assert time.monotonic() < end
        GLib.MainContext.default().iteration(False)


def widgets(parent, kind):
    result = []
    for child in parent.get_children():
        if isinstance(child, kind):
            result.append(child)
        if isinstance(child, Gtk.Container):
            result.extend(widgets(child, kind))
    return result


with patch("runtime.inventory", return_value=({"/dev/vda": ("virtual disk",)},
        {"02:00:00:00:00:01": ("eth0", "192.0.2.4", "UP")})):
    ui = Console(Fake(), "amd64", "fr")
    ui.toggle_language()
    ui.entry.set_text("TEST")
    ui.open()
    settle()
    assert len(ui.cards) == 1 and len(Fake.requests) == 1
    ui.cards[0].clicked()
    form = widgets(ui.body, Gtk.Button)
    submit = next(b for b in form if (b.get_label() or "").startswith("Prepare"))
    assert not submit.get_sensitive()
    next(w for w in widgets(ui.body, Gtk.ComboBoxText) if w.get_active_id() == "").set_active(1)
    assert not submit.get_sensitive()
    widgets(ui.body, Gtk.CheckButton)[0].set_active(True)
    assert submit.get_sensitive()
    submit.clicked()
    assert len(Fake.requests) == 1
    widgets(ui.body, Gtk.Entry)[0].set_text("ERASE")
    widgets(ui.body, Gtk.Button)[-1].clicked()
    settle()
    assert Fake.requests[1][1]["download_sha256"] == "d" * 64
    action = widgets(ui.body, Gtk.Button)[-1]
    assert action.get_label() == "Erase and install" and not action.get_sensitive()
    widgets(ui.body, Gtk.Entry)[0].set_text("ERASE /dev/vda")
    assert action.get_sensitive()
    assert len(Fake.requests) == 3
    ui.win.destroy()
