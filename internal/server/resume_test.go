package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// resumeMirror serves body and records the Range header of every request.
type resumeMirror struct {
	body   []byte
	ranges []string
	handle func(w http.ResponseWriter, r *http.Request) bool // true when it answered
}

func (m *resumeMirror) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.ranges = append(m.ranges, r.Header.Get("Range"))
	if m.handle != nil && m.handle(w, r) {
		return
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(m.body))
}

func TestDownloadResume(t *testing.T) {
	body := bytes.Repeat([]byte("0123456789abcdef"), 1<<14)
	digest := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	half := len(body) / 2
	resumed := fmt.Sprintf("bytes=%d-", half)
	corrupt := append([]byte("X"), body[1:half]...)
	cut := func(w http.ResponseWriter, r *http.Request) bool {
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		w.Write(body[:half])
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}
	for _, tc := range []struct {
		name     string
		part     []byte
		expected string
		handle   func(http.ResponseWriter, *http.Request) bool
		ranges   []string // expected Range header of each request
		fails    string   // expected error, empty on success
		left     int      // expected size of the remaining .part, 0 if deleted
	}{
		{name: "fresh", expected: digest(body), ranges: []string{""}},
		{name: "cut", expected: digest(body), handle: cut, ranges: []string{""}, fails: "EOF", left: half},
		{name: "cut without digest", handle: cut, ranges: []string{""}, fails: "EOF"},
		{name: "resume", part: body[:half], expected: strings.ToUpper(digest(body)), ranges: []string{resumed}},
		{name: "part without digest", part: corrupt, ranges: []string{""}},
		{name: "complete part", part: body, expected: digest(body)},
		{name: "range ignored", part: body[:half], expected: digest(body), ranges: []string{resumed},
			handle: func(w http.ResponseWriter, r *http.Request) bool { w.Write(body); return true }},
		{name: "oversized part", part: append(bytes.Clone(body), 'x'), expected: digest(body),
			ranges: []string{fmt.Sprintf("bytes=%d-", len(body)+1), ""}},
		{name: "wrong offset", part: body[:half], expected: digest(body), ranges: []string{resumed, ""},
			handle: func(w http.ResponseWriter, r *http.Request) bool {
				if r.Header.Get("Range") == "" {
					return false
				}
				w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", len(body)-1, len(body)))
				w.WriteHeader(206)
				w.Write(body)
				return true
			}},
		{name: "short range", part: body[:half], expected: digest(body), ranges: []string{resumed}, fails: "EOF", left: half + 10,
			handle: func(w http.ResponseWriter, r *http.Request) bool {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", half, half+9, len(body)))
				w.WriteHeader(206)
				w.Write(body[half : half+10])
				return true
			}},
		{name: "unavailable", part: body[:half], expected: digest(body), ranges: []string{resumed}, fails: "HTTP 503", left: half,
			handle: func(w http.ResponseWriter, r *http.Request) bool { w.WriteHeader(503); return true }},
		{name: "corrupted part", part: corrupt, expected: digest(body), ranges: []string{resumed}, fails: "SHA256 incorrect"},
		{name: "changed upstream", part: body[:half], expected: digest([]byte("older build")), ranges: []string{resumed}, fails: "SHA256 incorrect"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &resumeMirror{body: body, handle: tc.handle}
			server := httptest.NewServer(m)
			defer server.Close()
			dest := filepath.Join(t.TempDir(), "image.iso")
			if tc.part != nil {
				if err := os.WriteFile(dest+".part", tc.part, 0600); err != nil {
					t.Fatal(err)
				}
			}
			var size int64 = -1
			err := downloadWithSize(context.Background(), server.URL, dest, tc.expected, func(n int64) { size = n }, func(int64) {})
			if fmt.Sprintf("%q", m.ranges) != fmt.Sprintf("%q", tc.ranges) {
				t.Errorf("requests %q, want %q", m.ranges, tc.ranges)
			}
			part, partErr := os.Stat(dest + ".part")
			if tc.left == 0 && !os.IsNotExist(partErr) || tc.left > 0 && (partErr != nil || part.Size() != int64(tc.left)) {
				t.Errorf("unexpected part: %v %v", part, partErr)
			}
			got, readErr := os.ReadFile(dest)
			if tc.fails != "" {
				if err == nil || !strings.Contains(err.Error(), tc.fails) || readErr == nil {
					t.Fatalf("got %v, want %s", err, tc.fails)
				}
				return
			}
			if err != nil || !bytes.Equal(got, body) {
				t.Fatalf("wrong file: %v", err)
			}
			// Content-Length is absent when a handler writes a large body at once.
			if len(tc.ranges) > 0 && tc.name != "range ignored" && size != int64(len(body)) {
				t.Errorf("announced size %d, want the full %d", size, len(body))
			}
		})
	}
}

func TestInterruptedImageIsNotLocal(t *testing.T) {
	a := testCatalog(t)
	body := bytes.Repeat([]byte("pi"), 3<<20)
	half := len(body) / 2
	m := &resumeMirror{body: body, handle: func(w http.ResponseWriter, r *http.Request) bool {
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		w.Write(body[:half])
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}}
	server := httptest.NewServer(m)
	defer server.Close()
	r := Release{ID: "pi-1-arm64", Name: "Pi", OS: "raspios", Version: "1", Arch: "arm64", Format: "raw-xz",
		URL: server.URL, SHA256: fmt.Sprintf("%x", sha256.Sum256(body))}
	a.catalog[r.ID] = r
	if a.ensureMedia(r, true) == nil || a.isLocal(r) || a.ensureMedia(r, false) == nil {
		t.Fatal("partial image accepted")
	}
	if mib, ok := a.downloadProgress(Job{Status: "preparing", Image: r}); !ok || mib != 3 {
		t.Fatalf("progress should count the bytes on disk, got %d", mib)
	}
	m.handle = nil
	if err := a.ensureMedia(r, true); err != nil || !a.isLocal(r) {
		t.Fatal("resume failed", err)
	}
	if want := fmt.Sprintf("bytes=%d-", half); len(m.ranges) != 2 || m.ranges[1] != want {
		t.Fatalf("expected one resumed request, got %q", m.ranges)
	}
	part := imagePath(mediaDir(a.cfg.DataDir, r.ID), r) + ".part"
	if err := os.WriteFile(part, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	a.media(w, httptest.NewRequest("GET", "/media/"+r.ID+"/image.img.xz.part", nil))
	if w.Code != 404 {
		t.Fatal("served a partial image")
	}
}

func TestRemoveStaleParts(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "boot"), 0700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-8 * 24 * time.Hour)
	for _, name := range []string{"image.iso", "image.iso.part", "boot/linux.part"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Join(dir, name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	recent := filepath.Join(dir, "boot/initrd.gz.part")
	if err := os.WriteFile(recent, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	removeStaleParts(dir)
	if regularFile(filepath.Join(dir, "image.iso.part")) || regularFile(filepath.Join(dir, "boot/linux.part")) {
		t.Fatal("stale parts remain")
	}
	if !regularFile(recent) || !regularFile(filepath.Join(dir, "image.iso")) {
		t.Fatal("deleted a file that is still useful")
	}
}

func TestRemoveStalePartsStaysInDirectory(t *testing.T) {
	base := t.TempDir()
	old := time.Now().Add(-8 * 24 * time.Hour)
	stale := func(name string) string {
		t.Helper()
		path := filepath.Join(base, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// As a glob, "media[1]" would also match the sibling "media1".
	sibling := stale("media1/other.part")
	own := stale("media[1]/image.iso.part")
	outside := stale("outside/kernel.part")
	removeStaleParts(filepath.Join(base, "media[1]"))
	if regularFile(own) || !regularFile(sibling) {
		t.Fatal("removed the wrong parts")
	}
	if err := os.Symlink(filepath.Join(base, "outside"), filepath.Join(base, "media[1]", "boot")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	removeStaleParts(filepath.Join(base, "media[1]"))
	if !regularFile(outside) {
		t.Fatal("followed a symlinked boot directory")
	}
}
