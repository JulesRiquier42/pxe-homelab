package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testCatalog(t *testing.T) *App {
	t.Helper()
	return &App{
		cfg: Config{DataDir: t.TempDir(), BaseURL: "http://pxe.example.test"},
		ctx: context.Background(), jobs: map[string]*Job{}, local: map[string]Release{},
		catalog: map[string]Release{}, busy: map[string]chan struct{}{},
		codes: map[string]codeEntry{}, attempts: map[string][]time.Time{},
		sessions: map[string]time.Time{"session": time.Now().Add(time.Hour)},
	}
}

func testPlan(r Release) Plan {
	return Plan{Release: r.ID, Host: "node", User: "admin", Domain: "example.test", Disk: "/dev/sda",
		Password: "test-password-long", Confirm: "ERASE"}
}

func testPost(t *testing.T, handler http.HandlerFunc, path string, input any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", path, bytes.NewReader(b))
	req.Header.Set("X-PXE-Request", "1")
	req.AddCookie(&http.Cookie{Name: "pxe_session", Value: "session"})
	w := httptest.NewRecorder()
	handler(w, req)
	return w
}

func postBoot(a *App, path string, values url.Values) string {
	req := httptest.NewRequest("POST", path, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.boot(w, req)
	return w.Body.String()
}

func waitUntil(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for media preparation")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func waitForJob(t *testing.T, a *App) Job {
	t.Helper()
	var job Job
	waitUntil(t, func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.jobs) != 1 {
			t.Fatalf("expected one job, got %d", len(a.jobs))
		}
		for _, j := range a.jobs {
			job = *j
		}
		return job.Status != "preparing"
	})
	if job.Status != "ready" {
		t.Fatal(job.Error)
	}
	return job
}

func testMirror(t *testing.T) (Release, Release, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, req.URL.Path)
	}))
	t.Cleanup(mirror.Close)
	sum := func(path string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(path))) }
	iso := Release{ID: "debian-1-amd64", Name: "Debian", Version: "1", OS: "debian", Arch: "amd64",
		URL: mirror.URL + "/test.iso", SHA256: sum("/test.iso"), KernelURL: mirror.URL + "/linux",
		KernelSHA: sum("/linux"), InitrdURL: mirror.URL + "/initrd.gz", InitrdSHA: sum("/initrd.gz")}
	pi := Release{ID: "pi-1-arm64", Name: "Raspberry Pi OS Lite", OS: "raspios", Version: "1", Arch: "arm64",
		Format: "raw-xz", URL: mirror.URL + "/test.img.xz", SHA256: sum("/test.img.xz")}
	return iso, pi, &hits
}

func TestWebJobsRequireCachedMedia(t *testing.T) {
	a := testCatalog(t)
	iso, _, hits := testMirror(t)
	a.catalog[iso.ID] = iso
	p := testPlan(iso)
	if w := testPost(t, a.api, "/api/jobs", p); w.Code != 400 || len(a.jobs) != 0 {
		t.Fatalf("uncached web job accepted: %s", w.Body)
	}
	if w := testPost(t, a.api, "/api/fetch", map[string]string{"id": iso.ID, "sha256": "stale"}); w.Code != 409 {
		t.Fatal("stale confirmation accepted")
	}
	if hits.Load() != 0 {
		t.Fatal("unexpected mirror request")
	}
	if w := testPost(t, a.api, "/api/fetch", map[string]string{"id": iso.ID, "sha256": iso.SHA256}); w.Code != 200 {
		t.Fatal(w.Body)
	}
	waitUntil(t, func() bool { r := a.releases()[0]; return r.Local && !r.Busy })
	if w := testPost(t, a.api, "/api/jobs", p); w.Code != 200 {
		t.Fatal(w.Body)
	}
	waitForJob(t, a)
	dir := mediaDir(a.cfg.DataDir, iso.ID)
	if regularFile(imagePath(dir, iso)) {
		t.Fatal("the unused ISO was downloaded")
	}
	if err := os.Remove(filepath.Join(dir, "boot/initrd.gz")); err != nil {
		t.Fatal(err)
	}
	if a.releases()[0].Local || a.ensureMedia(iso, false) == nil {
		t.Fatal("missing boot file treated as local")
	}
	if w := testPost(t, a.api, "/api/jobs", p); w.Code != 400 {
		t.Fatal("deleted boot file silently requested")
	}
	if hits.Load() != 2 {
		t.Fatalf("expected only the explicitly requested kernel and initrd, got %d requests", hits.Load())
	}
}

func TestIPXECatalogConsent(t *testing.T) {
	a := testCatalog(t)
	iso, pi, hits := testMirror(t)
	a.catalog[iso.ID], a.catalog[pi.ID] = iso, pi
	p := testPlan(iso)
	for _, consent := range []string{"", "-", pi.SHA256, iso.SHA256} {
		a.codes["CLIENT"] = codeEntry{Expires: time.Now().Add(time.Minute)}
		menu := postBoot(a, "/boot/open?arch=x86_64", url.Values{"code": {"CLIENT"}})
		for _, label := range []string{"[Download required] Debian 1", "choose --default back", "set pxedownload " + iso.SHA256, "param download_sha256 ${pxedownload}"} {
			if !strings.Contains(menu, label) {
				t.Fatalf("missing %q in %s", label, menu)
			}
		}
		if strings.Contains(menu, pi.ID) || hits.Load() != 0 {
			t.Fatal("incompatible image or implicit download")
		}
		result := postBoot(a, "/boot/submit?code=CLIENT&arch=x86_64", url.Values{
			"release": {p.Release}, "host": {p.Host}, "domain": {p.Domain}, "user": {p.User},
			"password": {p.Password}, "disk": {p.Disk}, "confirm": {p.Confirm}, "download_sha256": {consent},
		})
		if consent != iso.SHA256 && (!strings.Contains(result, "Invalid settings") || len(a.jobs) != 0) {
			t.Fatal("accepted a missing or mismatched approval")
		}
	}
	j := waitForJob(t, a)
	w := httptest.NewRecorder()
	a.waitScript(w, j.ID, iso.Arch, "en")
	if hits.Load() != 2 || !strings.Contains(w.Body.String(), "/media/"+iso.ID+"/boot/linux") {
		t.Fatalf("unexpected installer response: %s", w.Body)
	}
	w = httptest.NewRecorder()
	a.fieldsScript(w, "NEXT", iso.Arch, "en")
	if !strings.Contains(w.Body.String(), "[Cached] Debian 1") || strings.Contains(w.Body.String(), "item approve") {
		t.Fatal("cached image requires another download")
	}
}

func TestPiCatalogConsent(t *testing.T) {
	a := testCatalog(t)
	iso, pi, hits := testMirror(t)
	a.catalog[iso.ID], a.catalog[pi.ID] = iso, pi
	for _, consent := range []string{"", iso.SHA256, pi.SHA256} {
		a.codes["CLIENT"] = codeEntry{Expires: time.Now().Add(time.Minute)}
		w := testPost(t, a.pi, "/pi/open", map[string]string{"code": "CLIENT"})
		var offered struct {
			Releases []releaseEntry `json:"releases"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &offered); err != nil || len(offered.Releases) != 1 || offered.Releases[0].ID != pi.ID || offered.Releases[0].Local {
			t.Fatalf("wrong Pi catalog: %s", w.Body)
		}
		if hits.Load() != 0 {
			t.Fatal("Pi catalog caused an implicit download")
		}
		w = testPost(t, a.pi, "/pi/plan", map[string]any{"code": "CLIENT", "plan": testPlan(pi), "download_sha256": consent})
		if consent != pi.SHA256 && (w.Code != 400 || len(a.jobs) != 0) {
			t.Fatal("Pi accepted missing or mismatched approval")
		}
	}
	j := waitForJob(t, a)
	w := httptest.NewRecorder()
	a.pi(w, httptest.NewRequest("GET", "/pi/recipe/"+j.ID, nil))
	if hits.Load() != 1 || !strings.Contains(w.Body.String(), "/media/"+pi.ID+"/image.img.xz") {
		t.Fatalf("unexpected Pi recipe: %s", w.Body)
	}
}

type metadataTransport func(*http.Request) (*http.Response, error)

func (f metadataTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMetadataRefreshDoesNotDownloadImages(t *testing.T) {
	a := testCatalog(t)
	digest := strings.Repeat("a", 64)
	original := httpClient
	t.Cleanup(func() { httpClient = original })
	httpClient = &http.Client{Transport: metadataTransport(func(r *http.Request) (*http.Response, error) {
		path := r.URL.Path
		if !strings.HasSuffix(path, "/") && !strings.HasSuffix(path, "SHA256SUMS") && !strings.HasSuffix(path, "sha256sums.txt") {
			t.Errorf("unexpected download on refresh: %s", path)
		}
		body := ""
		if strings.HasSuffix(path, "sha256sums.txt") {
			body = digest + "  archlinux-2026.01.01-x86_64.iso"
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	a.refresh()
	list := a.releases()
	if len(list) != 1 || list[0].OS != "arch" || list[0].Local || list[0].Busy {
		t.Fatalf("unexpected catalog: %+v", list)
	}
	if _, err := os.Stat(filepath.Join(a.cfg.DataDir, "media")); !os.IsNotExist(err) {
		t.Fatal("catalog refresh created local media")
	}

	// Simulate a later upstream build published under the same filename.
	cached := list[0].Release
	dir := mediaDir(a.cfg.DataDir, cached.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"image.iso", ".ready"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("cached"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a.local[cached.ID] = cached
	digest = strings.Repeat("b", 64)
	a.refresh()
	list = a.releases()
	if len(list) != 2 || !list[0].Local || list[0].ID != cached.ID || list[1].Local || list[1].SHA256 != digest {
		t.Fatalf("cached and new builds should be separate choices: %+v", list)
	}
}
