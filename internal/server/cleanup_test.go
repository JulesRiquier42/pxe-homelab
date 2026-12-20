package server

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestStartupRemovesOrphanedJobs(t *testing.T) {
	original := httpClient
	httpClient = &http.Client{Transport: metadataTransport(func(*http.Request) (*http.Response, error) {
		return nil, os.ErrDeadlineExceeded
	})}
	t.Cleanup(func() { httpClient = original })
	dir := t.TempDir()
	orphan := filepath.Join(dir, "jobs", "old")
	if err := os.MkdirAll(orphan, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orphan, "proxmox.iso"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := New(Config{DataDir: dir, BaseURL: "http://pxe.example.test"})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if _, err = os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatal("orphaned job survived startup")
	}
	if runtime.GOOS == "linux" {
		// A second instance would delete the first one's job files.
		if second, err := New(Config{DataDir: dir, BaseURL: "http://pxe.example.test"}); err == nil {
			second.Close()
			t.Fatal("second instance started on the same data directory")
		}
		if _, err = os.Stat(filepath.Join(dir, "jobs")); err != nil {
			t.Fatal("refused instance touched the data directory:", err)
		}
	}
	// Let the startup refresh finish before restoring the HTTP client.
	waitUntil(t, func() bool { a.mu.Lock(); defer a.mu.Unlock(); return !a.updated.IsZero() && !a.refreshing })
}

func TestDeleteMedia(t *testing.T) {
	a := testCatalog(t)
	_, pi, _ := testMirror(t)
	a.catalog[pi.ID] = pi
	if err := a.ensureMedia(pi, true); err != nil {
		t.Fatal(err)
	}
	remove := func(id string) int { return testPost(t, a.api, "/api/delete", map[string]string{"id": id}).Code }
	a.jobs["job"] = &Job{ID: "job", Status: "started", Image: pi, Expires: time.Now().Add(time.Hour)}
	if remove(pi.ID) != 409 || !a.isLocal(pi) {
		t.Fatal("deleted an image in use")
	}
	a.jobs["job"].Status = "finished"
	if remove("../jobs") != 409 || remove(pi.ID) != 200 {
		t.Fatal("unexpected delete result")
	}
	if _, err := os.Stat(mediaDir(a.cfg.DataDir, pi.ID)); !os.IsNotExist(err) {
		t.Fatal("files remain")
	}
	if list := a.releases(); len(list) != 1 || list[0].Local || list[0].Busy {
		t.Fatalf("release should be downloadable again: %+v", list)
	}
}

func TestRequireSpace(t *testing.T) {
	dir := t.TempDir()
	if err := requireSpace(dir, -1); err != nil {
		t.Fatal("an unknown size must not block:", err)
	}
	if _, ok := freeSpace(dir); !ok {
		t.Skip("free space unavailable on this system")
	}
	if err := requireSpace(dir, 1<<62); err == nil {
		t.Fatal("accepted a transfer larger than the disk")
	}
	if _, ok := freeSpace(filepath.Join(dir, "missing")); ok {
		t.Fatal("a missing directory must report an unknown free space")
	}
}
