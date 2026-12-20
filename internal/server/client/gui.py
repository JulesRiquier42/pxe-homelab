#!/usr/bin/env python3
"""Fullscreen, keyboard-operated PXE client for diskless Alpine Linux."""
import importlib.util
import os
from pathlib import Path
import subprocess
import threading
import time

import gi
gi.require_version("Gtk", "3.0")
gi.require_version("Gdk", "3.0")
from gi.repository import Gdk, GdkPixbuf, GLib, Gtk
import runtime
import catalog

HERE = Path(__file__).parent


def styled(widget, style):
    widget.get_style_context().add_class(style)
    return widget


def label(text, style=""):
    widget = Gtk.Label(label=text, xalign=0)
    widget.set_line_wrap(style not in ("brand", "active", "eyebrow"))
    return styled(widget, style)


def box(vertical=False, spacing=12):
    return Gtk.Box(orientation=Gtk.Orientation.VERTICAL if vertical else Gtk.Orientation.HORIZONTAL,
                   spacing=spacing)


def add(parent, widget, grow=False):
    parent.pack_start(widget, grow, grow, 0)
    return widget


def button(text, action, style=""):
    widget = styled(Gtk.Button(label=text), style)
    widget.connect("clicked", lambda *_: action())
    return widget


def scroll():
    widget = Gtk.ScrolledWindow()
    widget.set_policy(Gtk.PolicyType.NEVER, Gtk.PolicyType.AUTOMATIC)
    return widget


class Console:
    def __init__(self, api, platform, language):
        self.api = api
        self.platform = platform
        self.prefix = "/client/" + platform + "/"
        self.api.LANGUAGE = language
        self.t = api.text
        self.icons = {}
        self.layout = "us"
        self.busy = False
        self.pulsing = False
        self.active = None
        self.disks, self.nics = {}, {}
        self.win = Gtk.Window(title="PXE Homelab")
        self.win.set_decorated(False)
        screen = Gdk.Screen.get_default()
        css = Gtk.CssProvider()
        css.load_from_path(str(HERE / "theme.css"))
        Gtk.StyleContext.add_provider_for_screen(screen, css, Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)
        monitor = screen.get_display().get_primary_monitor() or screen.get_display().get_monitor(0)
        bounds = monitor.get_geometry()
        self.cols = 3 if bounds.width >= 1060 else 2 if bounds.width >= 730 else 1
        self.win.move(bounds.x, bounds.y)
        self.win.set_default_size(bounds.width, bounds.height)
        self.win.fullscreen()
        self.win.connect("delete-event", lambda *_: True)
        self.win.connect("key-press-event", self.key)
        root = box(True, 0)
        self.win.add(root)
        row = add(root, styled(box(False, 18), "header"))
        add(row, label("◈  PXE  HOMELAB", "brand"))
        self.machine = {"amd64": "UEFI   /   x86_64", "arm64": "UEFI   /   ARM64",
                        "pi5": "Raspberry Pi 5   /   ARM64"}[platform]
        self.device_label = add(row, label(self.machine, "eyebrow"), True)
        self.keyboard = add(row, button("F3   US", self.toggle_keyboard))
        self.language = add(row, button("", self.toggle_language))
        self.rail = add(root, styled(box(False, 22), "rail"))
        self.scroll = add(root, scroll(), True)
        self.body = box(True, 11)
        self.body.set_margin_start(max(26, (bounds.width - 1160) // 2))
        self.body.set_margin_end(self.body.get_margin_start())
        self.body.set_margin_top(17)
        self.body.set_margin_bottom(14)
        self.scroll.add(self.body)
        footer = add(root, styled(box(True, 6), "console"))
        row = add(footer, box())
        self.log_title = add(row, label("", "eyebrow"), True)
        self.hint = add(row, label("", "muted"))
        self.console = add(footer, scroll())
        self.console.set_size_request(-1, 86 if bounds.height >= 730 else 52)
        self.output = Gtk.TextView(editable=False, cursor_visible=False, wrap_mode=Gtk.WrapMode.WORD_CHAR)
        self.console.add(self.output)
        self.buffer = self.output.get_buffer()
        self.mark = self.buffer.create_mark("end", self.buffer.get_end_iter(), False)
        self.login()
        self.win.show_all()
        self.win.present()
        GLib.timeout_add(130, self.pulse)

    def toggle_keyboard(self):
        layout = "fr" if self.layout == "us" else "us"
        try:
            subprocess.run(["setxkbmap", layout], check=True)
            self.layout = layout
            self.keyboard.set_label("F3   " + layout.upper())
        except (OSError, subprocess.SubprocessError):
            self.log(self.t("Clavier inchangé", "Keyboard layout unchanged"))

    def toggle_language(self):
        if self.language.get_sensitive():
            self.api.LANGUAGE = self.t("en", "fr")
            if self.active == 0:
                self.login()
            else:
                self.catalog()

    def key(self, _, event):
        if event.keyval == Gdk.KEY_F3:
            self.toggle_keyboard()
            return True
        if self.busy:
            return False
        if event.keyval == Gdk.KEY_F2:
            self.toggle_language()
            return True
        if self.active == 1:
            focus = self.win.get_focus()
            if event.keyval in (Gdk.KEY_slash, Gdk.KEY_KP_Divide) and focus != self.search:
                self.search.grab_focus()
                self.search.select_region(0, -1)
                return True
            if focus == self.search and event.keyval in (Gdk.KEY_Down, Gdk.KEY_Return, Gdk.KEY_KP_Enter):
                self.first_result()
                return True
            if event.keyval == Gdk.KEY_F6:
                self.discover()
                return True
        if event.keyval == Gdk.KEY_Escape and self.active in (1, 2):
            (self.back if self.active == 1 else self.catalog)()
            return True
        if event.keyval == Gdk.KEY_F5 and self.active == 1:
            self.open()
            return True
        if self.active == 1 and self.win.get_focus() in self.cards:
            delta = {Gdk.KEY_Left: -1, Gdk.KEY_Right: 1, Gdk.KEY_Up: -self.cols,
                     Gdk.KEY_Down: self.cols}.get(event.keyval)
            if delta:
                i = self.cards.index(self.win.get_focus()) + delta
                if 0 <= i < len(self.cards):
                    self.cards[i].grab_focus()
                return True
        return False

    def page(self, stage, title, description):
        t = self.t
        self.active = stage
        self.pulsing = False
        self.language.set_sensitive(stage in (0, 1) and not self.busy)
        self.language.set_label(t("F2   English", "F2   Français"))
        info = self.machine
        if stage and self.cols == 3:
            info += "     ·     " + t("Disques", "Disks") + f"  {len(self.disks)}     ·     " + t("Interfaces", "NICs") + f"  {len(self.nics)}"
        self.device_label.set_text(info)
        self.log_title.set_text(t("●  JOURNAL EN DIRECT", "●  LIVE LOG"))
        self.hint.set_text(t("Tab  Naviguer     Entrée  Valider", "Tab  Navigate     Enter  Select"))
        for parent in (self.rail, self.body):
            for child in parent.get_children():
                child.destroy()
        items = [t("Accès", "Access"), t("Catalogue", "Catalog"),
                 t("Configuration", "Settings"), t("Installation", "Installation")]
        for i, name in enumerate(items):
            add(self.rail, label(f"{i+1:02}   {name}", "active" if i == stage else "step"))
        add(self.body, label(title, "title"))
        add(self.body, label(description, "muted"))
        self.scroll.get_vadjustment().set_value(0)

    def show(self, widget=None):
        self.win.show_all()
        if widget:
            widget.grab_focus()

    def log(self, message):
        self.buffer.insert(self.buffer.get_end_iter(), time.strftime("%H:%M:%S   ") + message + "\n")
        if self.buffer.get_line_count() > 400:
            self.buffer.delete(self.buffer.get_start_iter(), self.buffer.get_iter_at_line(50))
        self.output.scroll_to_mark(self.mark, 0, False, 0, 1)

    def work(self, task, done, failed=None):
        if self.busy:
            return
        self.busy = True
        self.body.set_sensitive(False)
        self.language.set_sensitive(False)

        def finish(result, error):
            self.busy = False
            self.body.set_sensitive(True)
            self.language.set_sensitive(self.active in (0, 1))
            self.pulsing = False
            if error is not None:
                # Do not log request URLs, kernel arguments, credentials or job tokens.
                message = str(error) if isinstance(error, RuntimeError) else type(error).__name__
                if failed:
                    failed()
                self.log(self.t("Erreur  ·  ", "Error  ·  ") + message)
            else:
                done(result)
            return False

        def worker():
            try:
                result = task()
            except Exception as error:
                GLib.idle_add(finish, None, error)
            else:
                GLib.idle_add(finish, result, None)
        threading.Thread(target=worker, daemon=True).start()

    def login(self):
        t = self.t
        self.page(0, t("Connexion au serveur", "Connect to server"),
                  t("Saisis le code temporaire de la console web. Vérifie le clavier avec F3.",
                    "Enter a temporary code from the web console. Check the keyboard layout with F3."))
        self.job = self.code = None
        self.releases = []
        self.extended = False
        self.query, self.architecture, self.availability = "", "compatible", "all"
        self.version_group = None
        self.buffer.set_text("")
        row = add(self.body, box())
        self.entry = add(row, Gtk.Entry(visibility=False, max_length=32, width_chars=21))
        self.entry.set_placeholder_text(t("Code à usage unique", "One-time code"))
        self.entry.connect("activate", lambda *_: self.open())
        add(row, button(t("Continuer  →", "Continue  →"), self.open, "primary"))
        self.log(t("Système en RAM prêt", "RAM environment ready") + "   ·   " + self.api.BASE)
        self.show(self.entry)

    def open(self, extended=False):
        extended = extended or self.extended
        if self.active == 0:
            self.code = self.entry.get_text().strip()
        if not self.code:
            return
        self.log(self.t("Détection du matériel…", "Detecting hardware…"))

        def load():
            devices = runtime.inventory()
            return devices, self.api.request(self.prefix + "open",
                                             {"code": self.code, "browse": True, "extended": extended})

        def loaded(result):
            (self.disks, self.nics), response = result
            for device in self.disks.values():
                self.log(device[0])
            for mac, (name, ip, _) in self.nics.items():
                self.log(f"{name}   ·   {mac}   {ip}")
            if response["kind"] == "job":
                self.wait(response)
            else:
                self.extended = extended
                self.releases = response["releases"]
                if response.get("warnings"):
                    self.log(self.t("Sources indisponibles  ·  ", "Unavailable sources  ·  ") +
                             ", ".join(response["warnings"]))
                self.log(self.t("Catalogue étendu chargé" if extended else "Catalogue chargé",
                                "Extended catalog loaded" if extended else "Catalog loaded"))
                self.catalog()
        self.work(load, loaded)

    def name(self, release):
        if release["os"] == "ubuntu-pi":
            return self.t("Ubuntu Server pour Pi", "Ubuntu Server for Pi")
        return release["name"]

    def catalog(self):
        t = self.t
        self.page(1, t("Choisir un système", "Choose an operating system"),
                  t("Cherche par nom ou version. F6 consulte les sources officielles sans télécharger les images.",
                    "Search by name or version. F6 checks official sources without downloading images."))
        bar = add(self.body, box(False, 10))
        self.search = add(bar, Gtk.Entry(text=self.query, max_length=100, width_chars=14), True)
        self.search.set_placeholder_text(t("/   Rechercher un OS ou une version", "/   Search OS or version"))
        self.search.get_accessible().set_name(t("Rechercher un OS", "Search for an OS"))
        self.search.connect("changed", self.filter_changed)
        self.search.connect("activate", lambda *_: self.first_result())
        if self.cols == 1:
            bar = add(self.body, box(False, 8))

        def selector(choices, selected, title):
            field = add(bar, Gtk.ComboBoxText())
            for key, name in choices:
                field.append(key, name)
            field.set_active_id(selected)
            field.get_accessible().set_name(title)
            field.connect("changed", self.filter_changed)
            return field

        self.arch_filter = selector([
            ("compatible", t("Cette machine", "This machine")),
            ("all", t("Toutes les architectures", "All architectures")),
            ("amd64", "x86_64  ·  amd64"), ("arm64", "ARM64  ·  aarch64")],
            self.architecture, "Architecture")
        self.cache_filter = selector([
            ("all", t("Toutes les images", "All images")), ("local", t("En cache", "Cached")),
            ("remote", t("Hors cache", "Not cached"))], self.availability, t("Disponibilité", "Availability"))
        if self.cols == 3:
            add(bar, button(t("F6   Catalogue étendu", "F6   Extended catalog"), self.discover, "accent"))
        row = add(self.body, box(False, 10))
        self.counter = add(row, label("", "muted"), True)
        if self.cols < 3:
            add(row, button(t("F6   Étendre", "F6   Discover"), self.discover, "accent"))
        add(row, button(t("F5   Actualiser", "F5   Refresh"), self.open))
        add(row, button(t("Échap   Retour", "Esc   Back"), self.back))
        self.results = add(self.body, box(True, 10))
        self.draw_results()
        self.show(self.cards[0] if self.cards else self.search)

    def back(self):
        if self.version_group:
            self.version_group = None
            self.draw_results()
            self.first_result()
        elif self.query:
            self.search.set_text("")
            self.search.grab_focus()
        elif self.architecture != "compatible" or self.availability != "all":
            self.arch_filter.set_active_id("compatible")
            self.cache_filter.set_active_id("all")
            self.first_result()
        else:
            self.login()

    def first_result(self):
        if self.cards:
            self.cards[0].grab_focus()
        else:
            self.search.grab_focus()

    def filter_changed(self, *_):
        self.query = self.search.get_text()
        self.architecture = self.arch_filter.get_active_id()
        self.availability = self.cache_filter.get_active_id()
        self.version_group = None
        self.draw_results()

    def discover(self):
        self.log(self.t("Consultation des index officiels…", "Checking official indexes…"))
        self.open(extended=True)

    def draw_results(self):
        t = self.t
        for child in self.results.get_children():
            child.destroy()
        matches = catalog.groups(self.releases, self.platform, self.query, self.architecture, self.availability)
        if self.version_group not in matches:
            self.version_group = None
        count = sum(map(len, matches.values()))
        mode = t("Étendu", "Extended") if self.extended else "Standard"
        if self.version_group:
            current = matches[self.version_group]
            self.counter.set_text(f"{self.name(current[0])}    /    {len(current)} versions")
        else:
            plural = "image" if count == 1 else "images"
            self.counter.set_text(f"{mode}    /    {len(matches)} OS    ·    {count} {plural}")
        self.cards = []
        if not matches:
            message = t("Aucun résultat. Essaie F6 ou modifie les filtres.",
                        "No results. Try F6 or change your filters.")
            if self.extended:
                message = t("Aucun résultat dans les sources prises en charge. Modifie la recherche ou les filtres.",
                            "No matching image in supported sources. Change the search or filters.")
            add(self.results, label(message, "warning"))
        if self.version_group:
            releases = matches[self.version_group]
            add(self.results, button(t("←   Tous les résultats", "←   All results"), self.back))
            entries = [[r] for r in releases]
        else:
            entries = list(matches.values())
        grid = add(self.results, Gtk.Grid(column_spacing=14, row_spacing=12, column_homogeneous=True))
        for i, releases in enumerate(entries):
            rel = releases[0]
            card = styled(Gtk.Button(), "card")
            col = box(True, 5)
            card.add(col)
            row = add(col, box())
            icon = {"ubuntu-pi": "ubuntu", "ubuntu-desktop": "ubuntu", "raspios-desktop": "raspios",
                    "pve": "proxmox", "pbs": "proxmox"}.get(rel["os"], rel["os"])
            if icon in ("debian", "ubuntu", "proxmox", "arch", "raspios", "rocky", "centos"):
                if icon not in self.icons:
                    self.icons[icon] = GdkPixbuf.Pixbuf.new_from_file_at_scale(
                        str(HERE / "logos" / (icon + ".png")), 36, 36, True)
                add(row, Gtk.Image.new_from_pixbuf(self.icons[icon]))
            add(row, label("", "muted"), True)
            local = sum(r["local"] for r in releases)
            if len(releases) > 1:
                state = t(f"{local} en cache", f"{local} cached") if local else t("À télécharger", "Download")
                detail = f"{len(releases)} versions   →"
            else:
                state = t("En cache", "Cached") if local else t("À télécharger", "Download")
                if rel.get("busy") and not local:
                    state = t("En préparation", "Preparing")
                detail = rel["version"]
            add(row, label(state, "local" if local else "remote"))
            add(col, label(self.name(rel), "name"))
            add(col, label(rel["arch"] + "   /   " + detail, "muted"))
            if not catalog.compatible(rel, self.platform):
                add(col, label(t("Incompatible avec cette machine", "Incompatible with this machine"), "warning"))
                if len(releases) == 1:
                    styled(card, "incompatible")
            grid.attach(card, i % self.cols, i // self.cols, 1, 1)
            card.connect("clicked", lambda _, group=releases: self.choose(group))
            self.cards.append(card)
        self.results.show_all()
        self.scroll.get_vadjustment().set_value(0)

    def choose(self, releases):
        rel = releases[0]
        if len(releases) > 1:
            self.version_group = (rel["os"], rel["arch"])
            self.draw_results()
            self.first_result()
        elif catalog.compatible(rel, self.platform):
            self.configure(rel)
        else:
            self.log(self.t("Installation bloquée pour cette machine.", "Installation blocked on this machine."))

    def configure(self, rel):
        if not catalog.compatible(rel, self.platform):
            return
        t = self.t
        if not self.disks or not self.nics or (rel.get("busy") and not rel["local"]):
            self.log(t("Disque, réseau ou image indisponible. Actualise avec F5.",
                       "Disk, network or image unavailable. Refresh with F5."))
            return
        self.page(2, self.name(rel) + "   /   " + rel["version"],
                  t("Laisse les trois champs réseau vides pour DHCP. Mot de passe de 12 caractères minimum.",
                    "Leave all three IP fields blank for DHCP. Passwords require at least 12 characters."))
        grid = add(self.body, Gtk.Grid(column_spacing=18, row_spacing=6, column_homogeneous=True))
        fields = {}
        proxmox = rel["os"] in ("pve", "pbs")
        entries = [("disk", t("Disque cible", "Target disk"), ""), ("mac", t("Interface réseau", "Network interface"), ""),
                   ("host", t("Nom d’hôte", "Hostname"), "node"), ("domain", t("Domaine", "Domain"), "home.arpa"),
                   ("user", t("Utilisateur", "User"), "admin"), ("password", t("Mot de passe", "Password"), ""),
                   ("cidr", "IPv4 / CIDR", ""), ("gateway", t("Passerelle", "Gateway"), ""), ("dns", "DNS", "")]
        if proxmox:
            entries.append(("email", "E-mail  ·  Proxmox", ""))
        for i, (key, title, default) in enumerate(entries):
            group = box(True, 2)
            grid.attach(group, i % 2, i // 2, 1, 1)
            add(group, label(title, "muted"))
            if key in ("disk", "mac"):
                field = Gtk.ComboBoxText()
                if key == "disk":
                    field.append("", t("Sélectionner un disque…", "Select a disk…"))
                    for path, data in self.disks.items():
                        field.append(path, data[0])
                else:
                    for mac, (name, ip, state) in self.nics.items():
                        field.append(mac, f"{name}   ·   {mac}   {ip or state}")
                field.set_active(0)
            else:
                field = Gtk.Entry(text=default, visibility=key != "password")
            fields[key] = add(group, field)
        if proxmox:
            add(self.body, label(t("Proxmox exige une IP statique et un e-mail. Le mot de passe s’applique à root.",
                                   "Proxmox requires a static IP and email. The password applies to root."), "warning"))
        consent = Gtk.CheckButton.new_with_label(t("Télécharger cette version sur le serveur", "Download this version on the server"))
        if not rel["local"]:
            add(self.body, consent)
        row = add(self.body, box())
        add(row, button(t("←  Catalogue", "←  Catalog"), self.catalog))
        submit = add(row, button(t("Préparer l’installation  →", "Prepare installation  →"),
                                 lambda: self.submit(rel, fields, consent), "primary"))
        def enable(*_):
            submit.set_sensitive(bool(fields["disk"].get_active_id()) and (rel["local"] or consent.get_active()))
        fields["disk"].connect("changed", enable)
        consent.connect("toggled", enable)
        enable()
        self.show(fields["disk"])

    def submit(self, rel, fields, consent):
        if not rel["local"] and not consent.get_active():
            return
        plan = {key: value.get_active_id() if key in ("disk", "mac") else value.get_text()
                for key, value in fields.items()}
        if not plan["disk"]:
            return
        # The server requires explicit ERASE even for job creation.
        self.page(2, self.name(rel) + "   /   " + plan["host"],
                  self.t("La préparation ne modifie pas le disque. Une dernière confirmation sera demandée.",
                         "Preparation leaves the disk untouched. You will be asked for final confirmation."))
        add(self.body, label(self.disks[plan["disk"]][0], "name"))
        add(self.body, label(plan["mac"] + "    /    " + (plan["cidr"] or "DHCP"), "muted"))
        confirm = add(self.body, Gtk.Entry(placeholder_text=self.t("Saisis ERASE pour autoriser l’effacement",
                                                                   "Type ERASE to authorize erasure")))
        row = add(self.body, box())
        add(row, button(self.t("Annuler", "Cancel"), self.catalog))

        def prepare():
            if confirm.get_text() != "ERASE":
                return
            plan.update(release=rel["id"], confirm=confirm.get_text())
            data = {"code": self.code, "plan": plan, "download_sha256": "" if rel["local"] else rel["sha256"]}
            self.work(lambda: self.api.request(self.prefix + "plan", data), self.wait, self.login)
        add(row, button(self.t("Confirmer la préparation", "Confirm preparation"), prepare, "primary"))
        self.show(confirm)


    def meter(self):
        self.caption = add(self.body, label("", "name"))
        self.bar = add(self.body, Gtk.ProgressBar())
        self.bar.set_pulse_step(0.05)
        self.previous = None
        self.pulsing = True

    def pulse(self):
        if self.pulsing:
            self.bar.pulse()
        return True

    def update(self, message, value=0, total=0):
        self.pulsing = not total
        if total:
            self.bar.set_fraction(min(1, value / total))
            message += f"    {100 * value / total:.0f} %"
        self.caption.set_text(message)
        if self.previous != message:
            self.log(message)
            self.previous = message

    def wait(self, result):
        self.job = result["id"]
        self.code = None
        self.page(3, self.t("Préparation du système", "Preparing your system"),
                  self.t("Le serveur prépare les fichiers de démarrage.", "The server is preparing the boot files."))
        self.meter()
        self.show()
        self.work(self.poll, self.ready, self.retry)

    def poll(self):
        t = self.t
        while True:
            result = self.api.request(self.prefix + "job/" + self.job)
            if result["status"] == "ready":
                return result
            if result["status"] != "preparing":
                raise RuntimeError(result.get(t("error", "errorEn")) or t("Installation inactive", "Job inactive"))
            if "download_mib" in result:
                mib = result["download_mib"]
                GLib.idle_add(self.update, t(f"Téléchargement  ·  {mib} Mio", f"Downloading  ·  {mib} MiB"),
                              mib << 20, result.get("total_bytes", 0))
            else:
                GLib.idle_add(self.update, t("Préparation des fichiers…", "Preparing files…"))
            time.sleep(2)

    def retry(self):
        add(self.body, button(self.t("Réessayer", "Retry"), lambda: self.wait({"id": self.job})))
        add(self.body, button(self.t("Retour à la connexion", "Back to sign-in"), self.login))
        self.show()

    def ready(self, state):
        t = self.t
        disk = state["disk"]
        self.log(t("Fichiers prêts", "Files ready"))
        self.page(3, self.name(state) + "   /   " + state["version"], state["host"] + "    " + state["mac"])
        if disk not in self.disks or (state["mac"] and state["mac"].lower() not in self.nics):
            add(self.body, label(t("Disque ou interface absent de cette machine.",
                                   "Disk or network interface missing from this machine."), "warning"))
            add(self.body, button(t("Retour", "Back"), self.login))
            self.show()
            return
        add(self.body, label(self.disks[disk][0], "name"))
        add(self.body, label(t("Toutes les données de ce disque seront perdues. Pour démarrer, saisis ",
                               "All data on this disk will be lost. To begin, type ") + "ERASE " + disk, "warning"))
        confirm = add(self.body, Gtk.Entry())
        row = add(self.body, box())
        add(row, button(t("Annuler", "Cancel"), self.login))
        launch = add(row, button(t("Effacer et installer", "Erase and install"), lambda: self.start(state), "danger"))
        launch.set_sensitive(False)
        confirm.connect("changed", lambda entry: launch.set_sensitive(entry.get_text() == "ERASE " + disk))
        self.show(confirm)

    def start(self, state):
        t = self.t
        self.page(3, self.name(state) + "   /   " + state["host"], self.disks[state["disk"]][0])
        self.meter()
        self.show()
        self.work(lambda: self.install(state), self.complete, self.stopped)

    def install(self, state):
        t = self.t
        disk = state["disk"]

        def verify():
            if not runtime.still_present(self.disks, disk, state["mac"]):
                raise RuntimeError(t("Le matériel a changé ou le disque est monté.",
                                     "Hardware changed or disk mounted."))

        phases = {"kernel": t("Noyau", "Kernel"), "initrd": "Initramfs", "iso": "Proxmox ISO",
                  "kexec": t("Passage à l’installateur…", "Starting installer…"),
                  "image": t("Écriture de l’image", "Writing image"),
                  "config": t("Configuration du système…", "Configuring system…")}
        phase = ""
        last = 0

        def step(key):
            nonlocal phase, last
            phase, last = phases[key], 0
            GLib.idle_add(self.update, phase)

        def progress(n, total):
            nonlocal last
            if n == total or time.monotonic() - last >= 0.4:
                last = time.monotonic()
                GLib.idle_add(self.update, f"{phase}   ·   {n >> 20} MiB", n, total)

        verify()
        if self.platform != "pi5":
            try:
                runtime.handoff(state["boot"], step, progress, verify)
            except (OSError, subprocess.SubprocessError, ValueError):
                verify()
                return self.api.request(self.prefix + "resume/" + self.job, {})["code"]
            raise RuntimeError(t("Transition interrompue", "Handoff interrupted"))
        recipe = self.api.request("/pi/recipe/" + self.job)
        if recipe["disk"] != disk or recipe["id"] != self.job:
            raise RuntimeError(t("Cible incohérente", "Target mismatch"))
        self.api.report(self.job, "start")
        try:
            verify()
            step("image")
            self.api.write_image(disk, recipe, progress)
            step("config")
            self.api.configure(disk, recipe)
            os.sync()
        except Exception:
            self.api.report(self.job, "failed")
            raise
        self.api.report(self.job, "finish")
        return None

    def stopped(self):
        self.caption.set_text(self.t("Installation interrompue. Vérifie le disque avant de démarrer.",
                                     "Installation interrupted. Check the disk before booting."))
        add(self.body, button(self.t("Retour", "Back"), self.login))
        self.show()

    def complete(self, code):
        t = self.t
        if code:
            self.log(t("Chargement direct impossible. Relais iPXE disponible.", "Direct loading unavailable. Continue in iPXE."))
            self.page(3, t("Relais iPXE nécessaire", "Continue in iPXE"),
                      t("Le chargement direct a échoué. Note ce code, redémarre en PXE, puis choisis I dans les 20 minutes. Vérifie le disque avant de saisir le code.",
                        "Direct loading failed. Save this code, reboot over PXE and press I within 20 minutes. Verify the disk before entering the code."))
            add(self.body, label(code, "title"))
            add(self.body, button(t("Redémarrer", "Restart"), lambda: subprocess.run(["reboot"], check=True)))
        else:
            self.update(t("Installation terminée. Démarre depuis le disque installé.",
                          "Installation complete. Boot from the installed disk."), 1, 1)
            add(self.body, button(t("Éteindre", "Power off"), lambda: subprocess.run(["poweroff"], check=True)))
        self.show()


if __name__ == "__main__":
    spec = importlib.util.spec_from_file_location("pxe", "/usr/local/bin/pxe-pi.py")
    backend = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(backend)
    platform = Path("/etc/pxe-platform").read_text().strip()
    lang = "en" if "pxe_lang=en" in Path("/proc/cmdline").read_text().split() else "fr"
    Console(backend, platform, lang)
    Gtk.main()
