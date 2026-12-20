package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLiveDiscovery(t *testing.T) {
	if os.Getenv("PXE_LIVE_TEST") != "1" {
		t.Skip("requires official mirrors")
	}
	found, warnings := extendedCatalog(context.Background())
	counts := map[string]int{}
	for _, r := range found {
		t.Log(r.OS, r.Arch, r.Version)
		counts[r.OS]++
	}
	t.Log("source warnings", warnings)
	for _, osName := range []string{"centos", "rocky", "ubuntu", "ubuntu-desktop", "ubuntu-pi", "pve", "pbs", "arch", "raspios", "raspios-desktop"} {
		if counts[osName] < 1 {
			t.Errorf("missing %s", osName)
		}
	}
}

func TestDiscoveryIsExplicitAndBounded(t *testing.T) {
	a := testCatalog(t)
	original := httpClient
	t.Cleanup(func() { httpClient = original })
	var calls atomic.Int32
	sum := strings.Repeat("a", 64)
	httpClient = &http.Client{Transport: metadataTransport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		path := r.URL.Path
		if r.URL.Scheme != "https" || r.URL.RawQuery != "" || !(strings.HasSuffix(path, "/") || strings.HasSuffix(path, "SHA256SUMS") || strings.HasSuffix(path, ".CHECKSUM") || strings.HasSuffix(path, ".SHA256SUM") || strings.HasSuffix(path, ".sha256") || strings.HasSuffix(path, "sha256sums.txt")) {
			t.Errorf("unexpected payload or query %s", r.URL)
		}
		body := ""
		switch {
		case r.URL.Host == "releases.ubuntu.com" && path == "/":
			body = `<a href="24.04/">LTS</a>`
		case path == "/24.04/SHA256SUMS":
			body = sum + " *ubuntu-24.04-desktop-amd64.iso\n" + sum + " *ubuntu-24.04.1-desktop-amd64.iso\ninvalid *ubuntu-24.04.2-desktop-amd64.iso"
		case path == "/releases/24.04/release/SHA256SUMS":
			body = sum + " *ubuntu-24.04-desktop-arm64.iso\n"
		case path == "/10-stream/BaseOS/x86_64/iso/":
			body = `<a href="CentOS-Stream-10-20260101.0-x86_64-boot.iso">boot</a>`
		case strings.HasSuffix(path, ".SHA256SUM"):
			body = fmt.Sprintf("SHA256 (CentOS-Stream-10-20260101.0-x86_64-boot.iso) = %s", sum)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	a.codes["CODE"] = codeEntry{Expires: time.Now().Add(time.Hour)}
	input := map[string]any{"code": "CODE", "browse": true}
	open := func() string { return testPost(t, a.client, "/client/amd64/open", input).Body.String() }
	open()
	input["extended"] = true
	input["code"] = "BAD"
	open()
	if calls.Load() != 0 {
		t.Fatal("unrequested or unauthenticated discovery")
	}
	input["code"] = "CODE"
	response := open()
	for _, id := range []string{"ubuntu-desktop-24-04-amd64", "ubuntu-desktop-24-04-1-amd64", "ubuntu-desktop-24-04-arm64", "centos-10-20260101-0-amd64"} {
		if !strings.Contains(response, id) {
			t.Fatalf("missing %s in %s", id, response)
		}
	}
	if strings.Contains(response, "24-04-2") || len(a.releases()) != 0 {
		t.Fatal("invalid checksum or standard catalog changed")
	}
	count := calls.Load()
	input["browse"] = false
	if strings.Contains(open(), "arm64") || calls.Load() != count {
		t.Fatal("incompatible results or discovery not cached")
	}
	rel, _ := a.release("ubuntu-desktop-24-04-arm64")
	w := testPost(t, a.client, "/client/amd64/plan", map[string]any{"code": "CODE", "plan": testPlan(rel), "download_sha256": sum})
	if w.Code == 200 || len(a.jobs) != 0 || calls.Load() != count {
		t.Fatal("incompatible install accepted")
	}
	a.codes["NEXT"] = codeEntry{Expires: time.Now().Add(time.Hour)}
	rel, _ = a.release("centos-10-20260101-0-amd64")
	w = testPost(t, a.client, "/client/amd64/plan", map[string]any{"code": "NEXT", "plan": testPlan(rel)})
	if w.Code == 200 || len(a.jobs) != 0 || calls.Load() != count {
		t.Fatal("unapproved extended download")
	}
	if !strings.Contains(installer(Plan{}, rel, "http://pxe.example.test", "test").Args, "10-stream/BaseOS/x86_64/os/") || !strings.Contains(seedFor(Plan{}, rel.OS, "origin", "id"), "minimal-environment") {
		t.Fatal("missing CentOS Kickstart")
	}
	if !strings.Contains(seedFor(Plan{}, "ubuntu-desktop", "origin", "id"), "autoinstall") {
		t.Fatal("missing Ubuntu Desktop seed")
	}
}

func TestApprovedExtendedImageEntersSharedCache(t *testing.T) {
	a := testCatalog(t)
	_, r, hits := testMirror(t)
	r.OS = "raspios-desktop"
	r.Name = "Raspberry Pi OS Desktop"
	r.ID = releaseID(r.OS, r.Version, r.Arch)
	a.extra = map[string]Release{r.ID: r}
	a.discoveryUntil = time.Now().Add(time.Minute)
	a.codes["SETUP"] = codeEntry{Expires: time.Now().Add(time.Hour)}
	path := "/client/pi5/"
	w := testPost(t, a.client, path+"open", map[string]any{"code": "SETUP", "extended": true})
	if w.Code != 200 || !strings.Contains(w.Body.String(), r.ID) || hits.Load() != 0 {
		t.Fatal("unexpected discovery or transfer")
	}
	plan := testPlan(r)
	w = testPost(t, a.client, path+"plan", map[string]any{"code": "SETUP", "plan": plan, "download_sha256": r.SHA256})
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	job := waitForJob(t, a)
	if job.Image.ID != r.ID || hits.Load() != 1 {
		t.Fatal("expected exactly one transfer of the approved image")
	}
	list := a.releases()
	if len(list) != 1 || !list[0].Local || list[0].ID != r.ID {
		t.Fatal("extended release missing from shared cache")
	}
	if err := a.ensureMedia(r, false); err != nil || hits.Load() != 1 {
		t.Fatal("cache should not transfer image again")
	}
}
