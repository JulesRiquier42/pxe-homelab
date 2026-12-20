package server

import (
	"archive/tar"
	"compress/gzip"
	"embed"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

//go:embed pi/*
var piFiles embed.FS

func (a *App) pi(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/pi/")
	if path == "bootstrap.apkovl.tar.gz" && r.Method == "GET" {
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Cache-Control", "no-store")
		gz := gzip.NewWriter(w)
		tw := tar.NewWriter(gz)
		add := func(name string, b []byte, mode int64) {
			_ = tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(b)), ModTime: time.Now()})
			_, _ = tw.Write(b)
		}
		local, _ := piFiles.ReadFile("pi/local.start")
		py, _ := piFiles.ReadFile("pi/pxe-pi.py")
		add("etc/local.d/pxe.start", local, 0755)
		add("usr/local/bin/pxe-pi.py", py, 0755)
		add("etc/pxe-base", []byte(a.cfg.BaseURL+"\n"), 0644)
		_ = tw.WriteHeader(&tar.Header{Name: "etc/runlevels/default/local", Typeflag: tar.TypeSymlink, Linkname: "../../init.d/local", Mode: 0777})
		tw.Close()
		gz.Close()
		return
	}
	if path == "modloop-rpi" && (r.Method == "GET" || r.Method == "HEAD") {
		serveSafe(w, r, "/srv/pxe-homelab/pi", "modloop-rpi")
		return
	}
	if strings.HasPrefix(path, "progress/") && r.Method == "GET" {
		j, ok := a.getJob(strings.TrimPrefix(path, "progress/"))
		n, e := strconv.ParseUint(r.URL.Query().Get("mib"), 10, 32)
		if !ok || j.Image.Format != "raw-xz" || e != nil || n > 1000000 {
			fail(w, 400, "Progression invalide")
			return
		}
		a.event("info", fmt.Sprintf("%s : image reçue, %d Mio", j.Host, n), fmt.Sprintf("%s · received %d MiB", j.Host, n))
		jsonOut(w, map[string]bool{"ok": true})
		return
	}
	if strings.HasPrefix(path, "job/") && r.Method == "GET" {
		j, ok := a.getJob(strings.TrimPrefix(path, "job/"))
		if !ok || j.Image.Format != "raw-xz" {
			fail(w, 404, "Installation inconnue")
			return
		}
		state := map[string]any{"status": j.Status, "error": j.Error, "errorEn": j.ErrorEN}
		if mib, ok := a.downloadProgress(j); ok {
			state["download_mib"] = mib
		}
		jsonOut(w, state)
		return
	}
	if strings.HasPrefix(path, "recipe/") && r.Method == "GET" {
		j, ok := a.getJob(strings.TrimPrefix(path, "recipe/"))
		if !ok || j.Image.Format != "raw-xz" || !contains([]string{"ready", "started", "finished"}, j.Status) {
			fail(w, 404, "Installation indisponible")
			return
		}
		p := j.Plan
		jsonOut(w, map[string]string{"id": j.ID, "os": j.Image.OS, "host": p.Host, "domain": p.Domain, "user": p.User, "hash": p.Hash, "disk": p.Disk, "cidr": p.CIDR, "gateway": p.Gateway, "dns": p.DNS, "sha256": j.Image.SHA256, "image": a.cfg.BaseURL + "/media/" + j.Image.ID + "/image.img.xz"})
		return
	}
	if r.Method != "POST" || (path != "open" && path != "plan") {
		http.NotFound(w, r)
		return
	}
	if !a.allowedAttempt(r) {
		fail(w, 429, "Trop de tentatives")
		return
	}
	var input struct {
		Code        string `json:"code"`
		Plan        Plan   `json:"plan"`
		DownloadSHA string `json:"download_sha256"`
	}
	if !decode(w, r, &input) {
		return
	}
	code := strings.ToUpper(strings.TrimSpace(input.Code))
	a.mu.Lock()
	c, ok := a.codes[code]
	if ok && time.Now().After(c.Expires) {
		ok = false
	}
	if path == "open" && ok && c.JobID != "" {
		j := a.jobs[c.JobID]
		if j == nil || j.Image.Format != "raw-xz" {
			ok = false
		} else {
			delete(a.codes, code)
		}
	}
	if path == "plan" && ok {
		if c.JobID != "" {
			ok = false
		} else {
			delete(a.codes, code)
		}
	}
	a.mu.Unlock()
	if !ok {
		fail(w, 400, "Code invalide, expiré ou incompatible")
		return
	}
	if path == "open" {
		if c.JobID != "" {
			jsonOut(w, map[string]string{"kind": "job", "id": c.JobID})
			return
		}
		list := []releaseEntry{}
		for _, rel := range a.releases() {
			if rel.Format == "raw-xz" {
				list = append(list, rel)
			}
		}
		jsonOut(w, map[string]any{"kind": "config", "releases": list})
		return
	}
	rel, ok := a.release(input.Plan.Release)
	if !ok || rel.Format != "raw-xz" {
		fail(w, 400, "Image Pi incompatible")
		return
	}
	j, e := a.beginJob(input.Plan, input.DownloadSHA)
	if e != nil {
		fail(w, 400, e.Error())
		return
	}
	jsonOut(w, map[string]string{"id": j.ID})
}
