package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func bootArch(s string) string {
	switch s {
	case "amd64", "x86_64":
		return "amd64"
	case "arm64", "aarch64":
		return "arm64"
	}
	return ""
}
func script(w http.ResponseWriter, s string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, s)
}

// Keep firmware labels ASCII-only for text consoles without UTF-8 fonts.
type bootLanguage string

func (lang bootLanguage) text(en, fr string) string {
	if lang == "fr" {
		return fr
	}
	return en
}

func (lang bootLanguage) query(arch string) string {
	return arch + "&lang=" + string(lang)
}

func (lang bootLanguage) error(w http.ResponseWriter, en, fr, base, arch string) {
	script(w, fmt.Sprintf("#!ipxe\necho %s\nsleep 4\nchain --replace %s/boot/menu?arch=%s\n", lang.text(en, fr), base, lang.query(arch)))
}

func (a *App) boot(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/boot/")
	base := a.cfg.BaseURL
	lang := bootLanguage("en")
	if r.URL.Query().Get("lang") == "fr" {
		lang = "fr"
	}
	arch := bootArch(r.URL.Query().Get("arch"))
	if arch == "" {
		arch = "amd64"
	}
	switch {
	case path == "menu" && r.Method == "GET":
		script(w, fmt.Sprintf(`#!ipxe
console --x 1024 --y 768 || echo
cpair --foreground 7 --background 0 1 || echo
cpair --foreground 0 --background 6 2 || echo
cpair --foreground 6 --background 0 3 || echo
:home
menu HOMELAB / %s
%sitem --key i start [I] %s
item --key l language [L] %s
item --key s shell [S] %s
item --key x exit [X] %s
item --gap %s
choose target || goto exit
goto ${target}
%s:language
chain --replace %s/boot/menu?arch=%s&lang=%s
:start
clear pxecode || echo
form HOMELAB / %s
item --secret pxecode %s
present || goto home
params
param code ${pxecode}
chain --replace %s/boot/open?arch=%s##params
:shell
shell
goto home
:exit
exit
`, lang.text("Network installer", "Installation reseau"),
			graphicalItem(arch, lang), lang.text("Browse the OS catalog or start a prepared installation", "Catalogue des OS ou installation preparee"),
			lang.text("Francais", "English"), lang.text("iPXE shell", "Console iPXE"), lang.text("Return to firmware", "Retour au firmware"),
			lang.text("Arrows to move / Enter to select / Esc to exit", "Fleches pour naviguer / Entree pour choisir / Echap pour quitter"),
			graphicalBoot(base, arch, lang), base, arch, lang.text("fr", "en"), lang.text("Installation code", "Code d'installation"),
			lang.text("One-time code from the admin console", "Code a usage unique de la console web"), base, lang.query(arch)))
	case path == "open" && r.Method == "POST":
		if !a.allowedAttempt(r) {
			lang.error(w, "Too many attempts", "Trop de tentatives", base, arch)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.ParseForm() != nil {
			lang.error(w, "Invalid request", "Requete invalide", base, arch)
			return
		}
		code := strings.ToUpper(strings.TrimSpace(r.PostForm.Get("code")))
		a.mu.Lock()
		c, ok := a.codes[code]
		if ok && time.Now().After(c.Expires) {
			ok = false
		}
		if ok && c.JobID != "" {
			j := a.jobs[c.JobID]
			if j == nil || j.Image.Arch != arch || j.Image.Format == "raw-xz" {
				ok = false
			} else {
				delete(a.codes, code)
			}
		}
		a.mu.Unlock()
		if !ok {
			lang.error(w, "Invalid or expired code, or incompatible architecture", "Code invalide, expire ou architecture incompatible", base, arch)
			return
		}
		if c.JobID != "" {
			a.waitScript(w, c.JobID, arch, lang)
			return
		}
		a.fieldsScript(w, code, arch, lang)
	case path == "submit" && r.Method == "POST":
		if !a.allowedAttempt(r) {
			lang.error(w, "Too many attempts", "Trop de tentatives", base, arch)
			return
		}
		code := strings.ToUpper(r.URL.Query().Get("code"))
		a.mu.Lock()
		c, ok := a.codes[code]
		if ok && (c.JobID != "" || time.Now().After(c.Expires)) {
			ok = false
		}
		if ok {
			delete(a.codes, code)
		}
		a.mu.Unlock()
		if !ok {
			lang.error(w, "Code expired, request a new code", "Code expire, demande un nouveau code", base, arch)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if r.ParseForm() != nil {
			lang.error(w, "Invalid form", "Formulaire invalide", base, arch)
			return
		}
		get := func(k string) string {
			s := strings.TrimSpace(r.PostForm.Get(k))
			if s == "-" {
				return ""
			}
			return s
		}
		p := Plan{Release: get("release"), Host: get("host"), Domain: get("domain"), User: get("user"), Password: r.PostForm.Get("password"), Disk: get("disk"), CIDR: get("cidr"), Gateway: get("gateway"), DNS: get("dns"), MAC: get("mac"), Email: get("email"), Confirm: get("confirm")}
		rel, ok := a.release(p.Release)
		if !ok || rel.Arch != arch || rel.Format == "raw-xz" {
			lang.error(w, "Invalid operating system", "Systeme incompatible", base, arch)
			return
		}
		j, e := a.beginJob(p, get("download_sha256"))
		if e != nil {
			a.event("warning", "Formulaire client refusé : "+e.Error(), "Client form rejected · "+englishError(e.Error()))
			lang.error(w, "Invalid settings, check the admin console and request a new code", "Parametres invalides, consulte le journal et demande un nouveau code", base, arch)
			return
		}
		a.waitScript(w, j.ID, arch, lang)
	case strings.HasPrefix(path, "wait/") && r.Method == "GET":
		a.waitScript(w, strings.TrimPrefix(path, "wait/"), arch, lang)
	default:
		http.NotFound(w, r)
	}
}
func (a *App) fieldsScript(w http.ResponseWriter, code, arch string, lang bootLanguage) {
	var b strings.Builder
	fmt.Fprintf(&b, "#!ipxe\n:systems\nmenu HOMELAB / %s\nitem --gap %s\n", lang.text("Choose an OS", "Choisir un OS"), lang.text("Arrows or digits to select / R to reload / Esc to go back", "Fleches ou chiffres pour choisir / R pour actualiser / Echap pour revenir"))
	var list []releaseEntry
	for _, r := range a.releases() {
		if r.Arch != arch || r.Format == "raw-xz" || !idRE.MatchString(r.ID) {
			continue
		}
		status := lang.text("Cached", "En cache")
		if !r.Local {
			if r.Busy {
				fmt.Fprintf(&b, "item --gap [%s] %s %s\n", lang.text("Preparing", "Preparation"), r.Name, r.Version)
				continue
			}
			if r.URL == "" || r.SHA256 == "" {
				continue
			}
			status = lang.text("Download required", "A telecharger")
		}
		number := len(list) + 1
		if number <= 9 {
			fmt.Fprintf(&b, "item --key %d %s [%d] [%s] %s %s\n", number, r.ID, number, status, r.Name, r.Version)
		} else {
			fmt.Fprintf(&b, "item %s [%s] %s %s\n", r.ID, status, r.Name, r.Version)
		}
		list = append(list, r)
	}
	fmt.Fprintf(&b, "item --key r reload [R] %s\nitem cancel %s\nchoose selected || goto cancel\ngoto ${selected}\n", lang.text("Reload the server catalog", "Actualiser le catalogue"), lang.text("Cancel", "Annuler"))
	for _, r := range list {
		fmt.Fprintf(&b, ":%s\nset pxerelease %s\nset pxedownload -\n", r.ID, r.ID)
		if !r.Local {
			fmt.Fprintf(&b, `menu %s / %s %s (%s)
item back %s
item approve %s
choose --default back decision || goto systems
iseq ${decision} approve || goto systems
set pxedownload %s
`, lang.text("Download to server?", "Telecharger sur le serveur ?"), r.Name, r.Version, r.Arch,
				lang.text("Back to the OS list", "Retour a la liste des OS"),
				lang.text("Download this image when I submit the installation", "Telecharger cette image a la validation de l'installation"), r.SHA256)
		}
		b.WriteString("goto fields\n")
	}
	fmt.Fprintf(&b, `:reload
params
param code %s
chain --replace %s/boot/open?arch=%s##params
:fields
clear pxepass || echo
clear pxeconfirm || echo
set pxehost node
set pxedomain home.arpa
set pxeuser admin
set pxedisk -
set pxecidr -
set pxegateway -
set pxedns -
set pxemac -
set pxeemail admin@home.arpa
form HOMELAB / %s
`, code, a.cfg.BaseURL, lang.query(arch), lang.text("Installation settings", "Parametres d'installation"))
	for _, field := range []struct{ key, en, fr string }{
		{"pxehost", "Hostname", "Nom d'hote"},
		{"pxedomain", "Domain", "Domaine"},
		{"pxeuser", "User (ignored for Proxmox)", "Utilisateur (ignore pour Proxmox)"},
		{"--secret pxepass", "New system password (12+ characters)", "Mot de passe systeme (12 caracteres min.)"},
		{"pxedisk", "Target disk, e.g. /dev/nvme0n1", "Disque cible, ex. /dev/nvme0n1"},
		{"pxecidr", "IPv4 CIDR or - for DHCP", "IPv4/prefixe ou - pour DHCP"},
		{"pxegateway", "Gateway or -", "Passerelle ou -"},
		{"pxedns", "DNS or -", "DNS ou -"},
		{"pxemac", "Network MAC or -", "Adresse MAC ou -"},
		{"pxeemail", "Email for Proxmox", "E-mail Proxmox"},
		{"pxeconfirm", "Type ERASE to erase the target disk", "Saisir ERASE pour effacer le disque cible"},
	} {
		fmt.Fprintf(&b, "item %s %s\n", field.key, lang.text(field.en, field.fr))
	}
	fmt.Fprintf(&b, `present || goto systems
params
param release ${pxerelease}
param download_sha256 ${pxedownload}
param host ${pxehost}
param domain ${pxedomain}
param user ${pxeuser}
param password ${pxepass}
param disk ${pxedisk}
param cidr ${pxecidr}
param gateway ${pxegateway}
param dns ${pxedns}
param mac ${pxemac}
param email ${pxeemail}
param confirm ${pxeconfirm}
chain --replace %s/boot/submit?code=%s&arch=%s##params
:cancel
chain --replace %s/boot/menu?arch=%s
`, a.cfg.BaseURL, code, lang.query(arch), a.cfg.BaseURL, lang.query(arch))
	script(w, b.String())
}
func (a *App) waitScript(w http.ResponseWriter, id, arch string, lang bootLanguage) {
	if len(id) != 32 {
		lang.error(w, "Invalid installation", "Installation invalide", a.cfg.BaseURL, arch)
		return
	}
	a.mu.Lock()
	j, ok := a.jobs[id]
	var copy Job
	if ok {
		copy = *j
	}
	a.mu.Unlock()
	if !ok || copy.Image.Arch != arch || time.Now().After(copy.Expires) {
		lang.error(w, "Installation expired or architecture mismatch", "Installation expiree ou architecture incompatible", a.cfg.BaseURL, arch)
		return
	}
	switch copy.Status {
	case "ready", "started", "finished":
		script(w, bootScript(copy.Plan, copy.Image, a.cfg.BaseURL, id))
	case "failed":
		lang.error(w, "Preparation failed, inspect the admin console", "Echec de la preparation, consulte le journal", a.cfg.BaseURL, arch)
	default:
		message := lang.text("Preparing installation...", "Preparation de l'installation...")
		if mib, ok := a.downloadProgress(copy); ok {
			message = fmt.Sprintf("%s %s %s ... %d MiB", lang.text("Downloading", "Telechargement de"), copy.Image.Name, copy.Image.Version, mib)
		}
		script(w, fmt.Sprintf("#!ipxe\necho HOMELAB / %s\nsleep 3\nchain --replace %s/boot/wait/%s?arch=%s\n", message, a.cfg.BaseURL, id, lang.query(arch)))
	}
}
func serveSafe(w http.ResponseWriter, r *http.Request, root, relative string) {
	if relative == "" || strings.Contains(relative, "\\") {
		http.NotFound(w, r)
		return
	}
	clean := filepath.Clean(relative)
	if clean != relative || strings.HasPrefix(clean, ".") || strings.Contains(clean, "/.") || strings.HasSuffix(clean, "manifest.json") {
		http.NotFound(w, r)
		return
	}
	// Resolve the root too. It may be relative or live behind a symlink.
	abs, e := filepath.Abs(root)
	if e == nil {
		abs, e = filepath.EvalSymlinks(abs)
	}
	if e != nil {
		http.NotFound(w, r)
		return
	}
	resolved, e := filepath.EvalSymlinks(filepath.Join(abs, clean))
	if e != nil || !strings.HasPrefix(resolved, abs+string(os.PathSeparator)) {
		http.NotFound(w, r)
		return
	}
	f, e := os.Open(resolved)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}
func (a *App) media(w http.ResponseWriter, r *http.Request) {
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/media/"), "/", 2)
	if len(parts) != 2 || !idRE.MatchString(parts[0]) || strings.HasSuffix(parts[1], ".part") {
		http.NotFound(w, r)
		return
	}
	dir := mediaDir(a.cfg.DataDir, parts[0])
	if _, e := os.Stat(filepath.Join(dir, ".ready")); e != nil {
		http.NotFound(w, r)
		return
	}
	serveSafe(w, r, dir, parts[1])
}
func (a *App) getJob(id string) (Job, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	j, ok := a.jobs[id]
	if !ok || time.Now().After(j.Expires) {
		return Job{}, false
	}
	return *j, true
}
func (a *App) seed(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/seed/"), "/")
	j, ok := a.getJob(parts[0])
	if !ok || (j.Status != "ready" && j.Status != "started" && j.Status != "finished") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if (j.Image.OS == "ubuntu" || j.Image.OS == "ubuntu-desktop") && len(parts) == 2 && r.Method == "GET" {
		switch parts[1] {
		case "user-data":
			script(w, seedFor(j.Plan, j.Image.OS, a.cfg.BaseURL, j.ID))
			return
		case "meta-data":
			script(w, "instance-id: "+j.ID+"\nlocal-hostname: "+j.Host+"\n")
			return
		default:
			http.NotFound(w, r)
			return
		}
	}
	if len(parts) != 1 || (r.Method != "GET" && r.Method != "POST") {
		http.NotFound(w, r)
		return
	}
	script(w, seedFor(j.Plan, j.Image.OS, a.cfg.BaseURL, j.ID))
}
func (a *App) report(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/report/"), "/")
	if len(parts) != 2 || r.Method != "GET" {
		http.NotFound(w, r)
		return
	}
	j, ok := a.getJob(parts[0])
	if !ok || !contains([]string{"start", "finish", "failed", "partition", "packages", "bootloader", "finalizing"}, parts[1]) {
		http.NotFound(w, r)
		return
	}
	if contains([]string{"partition", "packages", "bootloader", "finalizing"}, parts[1]) {
		a.event("info", j.Host+" : "+map[string]string{"partition": "partitionnement", "packages": "installation des paquets", "bootloader": "configuration du démarrage", "finalizing": "finalisation"}[parts[1]], j.Host+" · "+map[string]string{"partition": "partitioning", "packages": "installing packages", "bootloader": "configuring bootloader", "finalizing": "finalizing"}[parts[1]])
		fmt.Fprint(w, "ok")
		return
	}
	status := map[string]string{"start": "started", "finish": "finished", "failed": "failed"}[parts[1]]
	a.mu.Lock()
	if p, ok := a.jobs[j.ID]; ok {
		p.Status = status
	}
	a.mu.Unlock()
	a.event("info", j.Host+" : "+map[string]string{"start": "installation démarrée", "finish": "étape finale atteinte", "failed": "échec signalé"}[parts[1]], j.Host+" · "+map[string]string{"start": "installation started", "finish": "final stage reached", "failed": "failure reported"}[parts[1]])
	fmt.Fprint(w, "ok")
}
func (a *App) jobMedia(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/job-media/"), "/")
	if len(parts) != 2 || !contains([]string{"vmlinuz", "initrd.img", "proxmox.iso"}, parts[1]) {
		http.NotFound(w, r)
		return
	}
	j, ok := a.getJob(parts[0])
	if !ok || (j.Status != "ready" && j.Status != "started" && j.Status != "finished") || !contains([]string{"pve", "pbs"}, j.Image.OS) {
		http.NotFound(w, r)
		return
	}
	serveSafe(w, r, filepath.Join(a.cfg.DataDir, "jobs", j.ID), parts[1])
}

// The agent reports recognised stages only. Installer logs may contain credentials.
func (a *App) agent(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/agent/")
	j, ok := a.getJob(id)
	if !ok || !contains([]string{"debian", "ubuntu", "ubuntu-desktop"}, j.Image.OS) {
		http.NotFound(w, r)
		return
	}
	script(w, fmt.Sprintf(`#!/bin/sh
base='%s/report/%s'
log=/var/log/syslog
[ -f /var/log/installer/curtin-install.log ] && log=/var/log/installer/curtin-install.log
seen=" "
report_stage() {
 case "$seen" in *" $1 "*) return;; esac
 wget -q -O /dev/null "$base/$1" 2>/dev/null && seen="$seen$1 "
}
n=0
while [ "$n" -lt 720 ]; do
 if [ -f "$log" ]; then
  grep -Eiq 'partman|partitioning|storage-config' "$log" && report_stage partition
  grep -Eiq 'base-installer|pkgsel|installing packages|extracting|curtin.*extract' "$log" && report_stage packages
  grep -Eiq 'grub-installer|curthooks|installing.*grub' "$log" && report_stage bootloader
  grep -Eiq 'finish-install|install complete|installation complete' "$log" && report_stage finalizing
 fi
 sleep 10
 n=$((n+1))
done
`, a.cfg.BaseURL, id))
}
