package server

import (
	"embed"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed client/*.py client/*.css client/local.start client/logos/*.png
var clientFiles embed.FS

const clientRoot = "/srv/pxe-homelab/client"

func graphicalAvailable(platform string) bool {
	if platform == "pi5" {
		_, err := os.Stat(filepath.Join(clientRoot, "pi5.enabled"))
		return err == nil
	}
	for _, name := range []string{"vmlinuz-lts", "initramfs-lts", "modloop-lts"} {
		if info, err := os.Stat(filepath.Join(clientRoot, platform, name)); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return false
		}
	}
	return true
}

func graphicalItem(arch string, lang bootLanguage) string {
	if !graphicalAvailable(arch) {
		return ""
	}
	return "item --key g graphical [G] " + lang.text("Graphical installer in RAM", "Installation graphique en RAM") + "\n"
}

func graphicalBoot(base, arch string, lang bootLanguage) string {
	if !graphicalAvailable(arch) {
		return ""
	}
	root := base + "/client/" + arch
	return fmt.Sprintf(`:graphical
imgfree
kernel %s/vmlinuz-lts initrd=initramfs-lts modules=loop,squashfs,sd-mod,usb-storage ip=dhcp alpine_repo=http://dl-cdn.alpinelinux.org/alpine/v3.25/main modloop=%s/modloop-lts apkovl=%s/bootstrap.apkovl.tar.gz pxe_lang=%s console=tty1 || goto home
initrd --name initramfs-lts %s/initramfs-lts || goto home
boot || goto home
`, root, root, root, lang, root)
}

func compatible(r Release, platform string) bool {
	if platform == "pi5" {
		return r.Format == "raw-xz" && r.Arch == "arm64"
	}
	return r.Arch == platform && r.Format != "raw-xz"
}

func (a *App) client(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	platform, path, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/client/"), "/")
	if !ok || !contains([]string{"amd64", "arm64", "pi5"}, platform) {
		http.NotFound(w, r)
		return
	}
	switch {
	case path == "open" || path == "plan":
		a.clientCode(w, r, path, platform)
		return
	case platform != "pi5" && path == "bootstrap.apkovl.tar.gz" && r.Method == "GET":
		a.overlay(w, platform, true)
		return
	case platform != "pi5" && contains([]string{"vmlinuz-lts", "initramfs-lts", "modloop-lts"}, path) && (r.Method == "HEAD" || r.Method == "GET"):
		serveSafe(w, r, filepath.Join(clientRoot, platform), path)
		return
	}
	action, id, _ := strings.Cut(path, "/")
	j, ok := a.getJob(id)
	if !ok || !compatible(j.Image, platform) {
		http.NotFound(w, r)
		return
	}
	switch {
	case action == "job" && r.Method == "GET":
		state := map[string]any{"status": j.Status, "name": j.Image.Name, "os": j.Image.OS, "version": j.Image.Version, "host": j.Host, "disk": j.Plan.Disk, "mac": j.Plan.MAC, "error": j.Error, "errorEn": j.ErrorEN}
		if mib, ok := a.downloadProgress(j); ok {
			state["download_mib"] = mib
			if size, ok := a.lengths.Load(j.Image.ID); ok {
				state["total_bytes"] = size
			}
		}
		if j.Status == "ready" && platform != "pi5" {
			state["boot"] = installer(j.Plan, j.Image, a.cfg.BaseURL, j.ID)
		}
		jsonOut(w, state)
	case action == "resume" && r.Method == "POST" && j.Status == "ready" && platform != "pi5":
		// If kexec is blocked, the original one-time code has already been consumed.
		code := strings.ToUpper(randomHex(6))
		a.mu.Lock()
		for key, c := range a.codes {
			if c.JobID == id {
				delete(a.codes, key)
			}
		}
		a.codes[code] = codeEntry{JobID: id, Expires: time.Now().Add(20 * time.Minute)}
		a.mu.Unlock()
		jsonOut(w, map[string]string{"code": code})
	default:
		http.NotFound(w, r)
	}
}
