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
func bootError(w http.ResponseWriter, msg, base, arch string) {
	script(w, fmt.Sprintf("#!ipxe\necho %s\nsleep 4\nchain --replace %s/boot/menu?arch=%s\n", msg, base, arch))
}
func (a *App) boot(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/boot/")
	base := a.cfg.BaseURL
	arch := bootArch(r.URL.Query().Get("arch"))
	if arch == "" {
		arch = "amd64"
	}
	switch {
	case path == "menu" && r.Method == "GET":
		script(w, fmt.Sprintf(`#!ipxe
console --x 1024 --y 768 || echo
menu HOMELAB / Network installer
item start Browse the OS catalog or start a prepared installation
item shell iPXE shell
item exit Return to firmware
choose target || goto exit
goto ${target}
:start
form HOMELAB / Installation code
item --secret pxecode One-time code from the admin console
present || goto exit
params
param code ${pxecode}
chain --replace %s/boot/open?arch=%s##params
:shell
shell
goto start
:exit
exit
`, base, arch))
	case path == "open" && r.Method == "POST":
		if !a.allowedAttempt(r) {
			bootError(w, "Too many attempts", base, arch)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.ParseForm() != nil {
			bootError(w, "Invalid request", base, arch)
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
			bootError(w, "Invalid or expired code, or incompatible architecture", base, arch)
			return
		}
		if c.JobID != "" {
			a.waitScript(w, c.JobID, arch)
			return
		}
		a.fieldsScript(w, code, arch)
	case path == "submit" && r.Method == "POST":
		if !a.allowedAttempt(r) {
			bootError(w, "Too many attempts", base, arch)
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
			bootError(w, "Code expired, request a new code", base, arch)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if r.ParseForm() != nil {
			bootError(w, "Invalid form", base, arch)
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
			bootError(w, "Invalid operating system", base, arch)
			return
		}
		j, e := a.beginJob(p, get("download_sha256"))
		if e != nil {
			a.event("warning", "Formulaire client refusé : "+e.Error())
			bootError(w, "Invalid settings; check the admin console and request a new code", base, arch)
			return
		}
		a.waitScript(w, j.ID, arch)
	case strings.HasPrefix(path, "wait/") && r.Method == "GET":
		a.waitScript(w, strings.TrimPrefix(path, "wait/"), arch)
	default:
		http.NotFound(w, r)
	}
}
func (a *App) fieldsScript(w http.ResponseWriter, code, arch string) {
	var b strings.Builder
	b.WriteString("#!ipxe\n:systems\nmenu HOMELAB / Choose an OS\n")
	var list []releaseEntry
	for _, r := range a.releases() {
		if r.Arch != arch || r.Format == "raw-xz" || !idRE.MatchString(r.ID) {
			continue
		}
		status := "Cached"
		if !r.Local {
			if r.Busy {
				fmt.Fprintf(&b, "item --gap [Preparing] %s %s\n", r.Name, r.Version)
				continue
			}
			if r.URL == "" || r.SHA256 == "" {
				continue
			}
			status = "Download required"
		}
		fmt.Fprintf(&b, "item %s [%s] %s %s\n", r.ID, status, r.Name, r.Version)
		list = append(list, r)
	}
	b.WriteString("item reload Reload the server catalog\nitem cancel Cancel\nchoose selected || goto cancel\ngoto ${selected}\n")
	for _, r := range list {
		fmt.Fprintf(&b, ":%s\nset pxerelease %s\nset pxedownload -\n", r.ID, r.ID)
		if !r.Local {
			fmt.Fprintf(&b, `menu Download %s %s (%s) to the server?
item back Back to the OS list
item approve Download this image when I submit the installation
choose --default back decision || goto systems
iseq ${decision} approve || goto systems
set pxedownload %s
`, r.Name, r.Version, r.Arch, r.SHA256)
		}
		b.WriteString("goto fields\n")
	}
	fmt.Fprintf(&b, `:reload
params
param code %s
chain --replace %s/boot/open?arch=%s##params
:fields
set pxehost node
set pxedomain home.arpa
set pxeuser admin
set pxedisk -
set pxecidr -
set pxegateway -
set pxedns -
set pxemac -
set pxeemail admin@home.arpa
form HOMELAB / Installation settings
item pxehost Hostname
item pxedomain Domain
item pxeuser User (ignored for Proxmox)
item --secret pxepass New system password (12+ characters)
item pxedisk Target disk, e.g. /dev/nvme0n1
item pxecidr IPv4 CIDR or - for DHCP
item pxegateway Gateway or -
item pxedns DNS or -
item pxemac Network MAC or -
item pxeemail Email for Proxmox
item pxeconfirm Type ERASE to erase the target disk
present || goto cancel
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
`, code, a.cfg.BaseURL, arch, a.cfg.BaseURL, code, arch, a.cfg.BaseURL, arch)
	script(w, b.String())
}
func (a *App) waitScript(w http.ResponseWriter, id, arch string) {
	if len(id) != 32 {
		bootError(w, "Invalid installation", a.cfg.BaseURL, arch)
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
		bootError(w, "Installation expired or architecture mismatch", a.cfg.BaseURL, arch)
		return
	}
	switch copy.Status {
	case "ready", "started", "finished":
		script(w, bootScript(copy.Plan, copy.Image, a.cfg.BaseURL, id))
	case "failed":
		bootError(w, "Preparation failed; inspect the admin console", a.cfg.BaseURL, arch)
	default:
		message := "Preparing installation..."
		if mib, ok := a.downloadProgress(copy); ok {
			message = fmt.Sprintf("Downloading %s %s on the server... %d MiB", copy.Image.Name, copy.Image.Version, mib)
		}
		script(w, fmt.Sprintf("#!ipxe\necho HOMELAB / %s\nsleep 3\nchain --replace %s/boot/wait/%s?arch=%s\n", message, a.cfg.BaseURL, id, arch))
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
	path := filepath.Join(root, clean)
	resolved, e := filepath.EvalSymlinks(path)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	abs, e := filepath.Abs(root)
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
	if len(parts) != 2 || !idRE.MatchString(parts[0]) {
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
	if j.Image.OS == "ubuntu" && len(parts) == 2 && r.Method == "GET" {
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
		a.event("info", j.Host+" : "+map[string]string{"partition": "partitionnement", "packages": "installation des paquets", "bootloader": "configuration du démarrage", "finalizing": "finalisation"}[parts[1]])
		fmt.Fprint(w, "ok")
		return
	}
	status := map[string]string{"start": "started", "finish": "finished", "failed": "failed"}[parts[1]]
	a.mu.Lock()
	if p, ok := a.jobs[j.ID]; ok {
		p.Status = status
	}
	a.mu.Unlock()
	a.event("info", j.Host+" : "+map[string]string{"start": "installation démarrée", "finish": "étape finale atteinte", "failed": "échec signalé"}[parts[1]])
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
	if !ok || !contains([]string{"debian", "ubuntu"}, j.Image.OS) {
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
