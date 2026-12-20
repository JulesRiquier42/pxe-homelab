package server

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestClientOverlay(t *testing.T) {
	a := testCatalog(t)
	w := httptest.NewRecorder()
	a.client(w, httptest.NewRequest("GET", "/client/arm64/bootstrap.apkovl.tar.gz", nil))
	gz, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	files := map[string]string{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		files[h.Name] = string(data)
	}
	if files["etc/pxe-platform"] != "arm64\n" || !strings.Contains(files["etc/local.d/pxe.start"], "xinit") {
		t.Fatal("missing startup configuration")
	}
	for _, path := range []string{"etc/.default_boot_services", "etc/runlevels/default/local", "usr/local/bin/pxe-pi.py", "usr/local/client/gui.py", "usr/local/client/catalog.py", "usr/local/client/logos/centos.png", "usr/local/client/runtime.py", "usr/local/client/theme.css", "usr/local/client/logos/ubuntu.png"} {
		if _, ok := files[path]; !ok {
			t.Errorf("missing %s", path)
		}
	}
}

func TestGraphicalClientFlow(t *testing.T) {
	a := testCatalog(t)
	iso, pi, hits := testMirror(t)
	a.catalog[iso.ID], a.catalog[pi.ID] = iso, pi
	a.codes["CODE"] = codeEntry{Expires: time.Now().Add(time.Hour)}
	for _, p := range []string{"amd64", "arm64", "pi5"} {
		w := testPost(t, a.client, "/client/"+p+"/open", map[string]string{"code": "CODE"})
		if w.Code != 200 || strings.Contains(w.Body.String(), iso.ID) != (p == "amd64") || strings.Contains(w.Body.String(), pi.ID) != (p == "pi5") {
			t.Fatalf("bad %s catalog %s", p, w.Body)
		}
	}
	payload := map[string]any{"code": "CODE", "plan": testPlan(iso)}
	if w := testPost(t, a.client, "/client/amd64/plan", payload); w.Code == 200 || hits.Load() != 0 {
		t.Fatal("unapproved download")
	}
	a.codes["NEXT"] = codeEntry{Expires: time.Now().Add(time.Hour)}
	payload["code"], payload["download_sha256"] = "NEXT", iso.SHA256
	if w := testPost(t, a.client, "/client/amd64/plan", payload); w.Code != 200 {
		t.Fatal(w.Body)
	}
	job := waitForJob(t, a)
	if hits.Load() == 0 {
		t.Fatal("missing transfer")
	}
	if w := testPost(t, a.client, "/client/amd64/plan", payload); w.Code == 200 {
		t.Fatal("replayed code")
	}
	for _, p := range []string{"amd64", "arm64", "pi5"} {
		w := httptest.NewRecorder()
		a.client(w, httptest.NewRequest("GET", "/client/"+p+"/job/"+job.ID, nil))
		if p != "amd64" {
			if w.Code != 404 {
				t.Fatal("cross-platform job")
			}
			continue
		}
		if w.Code != 200 || !strings.Contains(w.Body.String(), "/boot/linux") || strings.Contains(w.Body.String(), job.Plan.Hash) || strings.Contains(w.Body.String(), "password") {
			t.Fatalf("bad job state %d", w.Code)
		}
	}
	w := testPost(t, a.client, "/client/amd64/resume/"+job.ID, struct{}{})
	var data map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || data["code"] == "" {
		t.Fatal("no recovery code")
	}
	values := url.Values{"code": {data["code"]}}
	for _, expect := range []bool{true, false} {
		if strings.Contains(postBoot(a, "/boot/open?arch=amd64", values), "Debian installer") != expect {
			t.Fatal("unexpected recovery code behavior")
		}
	}
}

func TestInstallerHandoffMatchesIPXE(t *testing.T) {
	for _, name := range []string{"ubuntu", "ubuntu-desktop", "centos", "arch", "rocky", "debian", "pve", "pbs"} {
		r := Release{OS: name, ID: "os-1", Repo: "https://example.test/rocky"}
		spec := installer(Plan{}, r, "http://pxe.example.test", "test")
		script := bootScript(Plan{}, r, "http://pxe.example.test", "test")
		if spec.Kernel == "" || !strings.Contains(script, "kernel "+spec.Kernel+" "+spec.Args+"\ninitrd "+spec.Initrd+"\n") || (spec.ISO != "") != (name == "pve" || name == "pbs") {
			t.Error(name)
		}
	}
}
