"""Run with xvfb-run. Use simulated hardware and stop before installation."""
from pathlib import Path
import sys
import time
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "internal/server/client"))
from gui import Console, Gtk, GLib, Gdk
from types import SimpleNamespace


class Fake:
    BASE = "http://pxe.example.test"
    requests = []

    def text(self, fr, en):
        return fr if self.LANGUAGE == "fr" else en

    def request(self, path, data=None):
        self.requests.append((path, data))
        if path.endswith("/open"):
            releases = [
                dict(os="debian", id="demo", name="Debian", arch="amd64", version="13",
                     sha256="d" * 64, local=False)]
            if data["extended"]:
                releases.extend([
                    dict(os="debian", id="cached", name="Debian", arch="amd64", version="12",
                         sha256="a" * 64, local=True),
                    dict(os="centos", id="other", name="CentOS Stream", arch="arm64", version="10",
                         sha256="b" * 64, local=False)])
            return {"kind": "config", "releases": releases}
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
    ui.open()
    assert ui.feedback.get_visible() and not Fake.requests
    ui.entry.set_text("TEST")
    ui.toggle_language()
    assert ui.entry.get_text() == "TEST"
    ui.toggle_theme()
    assert ui.light and ui.entry.get_text() == "TEST"
    ui.toggle_theme()
    ui.open()
    settle()
    assert len(ui.cards) == 1 and len(Fake.requests) == 1
    def press(keyval):
        assert ui.key(None, SimpleNamespace(keyval=keyval))

    press(Gdk.KEY_slash)
    assert ui.win.get_focus() == ui.search
    ui.search.set_text("centos")
    assert len(ui.cards) == 0 and len(Fake.requests) == 1
    press(Gdk.KEY_F6)
    settle()
    assert Fake.requests[-1][1]["extended"] and "centos" not in str(Fake.requests[-1][1])
    assert not ui.cards and ui.query == "centos"
    ui.arch_filter.set_active_id("arm64")
    assert len(ui.cards) == 1
    ui.cards[0].clicked()
    assert ui.active == 1 and len(Fake.requests) == 2
    press(Gdk.KEY_Escape)
    assert ui.query == "" and ui.architecture == "arm64"
    press(Gdk.KEY_Escape)
    assert ui.architecture == "compatible"
    ui.cache_filter.set_active_id("local")
    assert len(ui.cards) == 1
    ui.cache_filter.set_active_id("all")
    press(Gdk.KEY_slash)
    ui.search.set_text("deB")
    press(Gdk.KEY_Down)
    assert ui.win.get_focus() == ui.cards[0]
    ui.cards[0].clicked()
    assert len(ui.cards) == 2 and ui.version_group == ("debian", "amd64")
    press(Gdk.KEY_Right)
    assert ui.win.get_focus() == ui.cards[1]
    press(Gdk.KEY_Escape)
    assert ui.query == "deB" and ui.version_group is None
    press(Gdk.KEY_slash)
    ui.search.set_text("Debian 13")
    press(Gdk.KEY_Return)
    assert ui.win.get_focus() == ui.cards[0]
    ui.cards[0].clicked()
    form = widgets(ui.body, Gtk.Button)
    submit = next(b for b in form if (b.get_label() or "").startswith("Prepare"))
    assert not submit.get_sensitive()
    next(w for w in widgets(ui.body, Gtk.ComboBoxText) if w.get_active_id() == "").set_active(1)
    assert not submit.get_sensitive()
    widgets(ui.body, Gtk.CheckButton)[0].set_active(True)
    assert submit.get_sensitive()
    submit.clicked()
    assert len(Fake.requests) == 2
    # Missing password is caught before consuming a code.
    assert ui.feedback.get_visible() and len(Fake.requests) == 2
    password = next(w for w in widgets(ui.body, Gtk.Entry) if not w.get_visibility())
    password.set_text("example-only-test")
    press(Gdk.KEY_F4)
    assert ui.light and password.get_text() == "example-only-test"
    submit.clicked()
    assert not widgets(ui.body, Gtk.Button)[-1].get_sensitive()
    press(Gdk.KEY_Escape)
    assert next(w for w in widgets(ui.body, Gtk.ComboBoxText) if w.get_active_id() == "/dev/vda")
    password = next(w for w in widgets(ui.body, Gtk.Entry) if not w.get_visibility())
    assert not password.get_text()
    password.set_text("example-only-test")
    consent = widgets(ui.body, Gtk.CheckButton)[0]
    assert not consent.get_active()
    consent.set_active(True)
    widgets(ui.body, Gtk.Button)[-1].clicked()
    widgets(ui.body, Gtk.Entry)[0].set_text("ERASE")
    widgets(ui.body, Gtk.Button)[-1].clicked()
    settle()
    assert Fake.requests[2][1]["download_sha256"] == "d" * 64
    action = widgets(ui.body, Gtk.Button)[-1]
    assert action.get_label() == "Erase and install" and not action.get_sensitive()
    widgets(ui.body, Gtk.Entry)[0].set_text("ERASE /dev/vda")
    assert action.get_sensitive()
    assert len(Fake.requests) == 4
    ui.win.destroy()
