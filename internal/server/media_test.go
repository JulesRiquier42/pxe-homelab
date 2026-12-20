package server

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestServeSafeRoots(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires slash-separated paths")
	}
	base := t.TempDir()
	write := func(name string) {
		t.Helper()
		path := filepath.Join(base, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("data/boot/linux")
	write("secret")
	get := func(root, name string) int {
		w := httptest.NewRecorder()
		serveSafe(w, httptest.NewRequest("GET", "/", nil), root, name)
		return w.Code
	}
	t.Chdir(base)
	for _, root := range []string{filepath.Join(base, "data"), "data"} {
		if code := get(root, "boot/linux"); code != 200 {
			t.Errorf("%s: %d", root, code)
		}
		if code := get(root, "../secret"); code != 404 {
			t.Errorf("%s: traversal returned %d", root, code)
		}
	}
	if err := os.Symlink(filepath.Join(base, "data"), filepath.Join(base, "link")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if code := get(filepath.Join(base, "link"), "boot/linux"); code != 200 {
		t.Errorf("symlinked root: %d", code)
	}
	if err := os.Symlink(filepath.Join(base, "secret"), filepath.Join(base, "data/boot/escape")); err != nil {
		t.Fatal(err)
	}
	if code := get(filepath.Join(base, "data"), "boot/escape"); code != 404 {
		t.Errorf("escaping symlink returned %d", code)
	}
}
