package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// The test binary stands in for xorriso, bsdtar and zstd when it runs under
// their names, so these tests need neither the tools nor a Proxmox ISO.
func init() {
	log := os.Getenv("PXE_FAKE_TOOLS")
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	if log == "" || !contains([]string{"xorriso", "bsdtar", "zstd"}, name) {
		return
	}
	args := strings.Join(os.Args[1:], " ")
	f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err == nil {
		_, err = fmt.Fprintln(f, name, args)
		f.Close()
	}
	if err != nil {
		os.Exit(2)
	}
	switch name {
	case "xorriso":
		fmt.Println("-volume_date uuid '2026010100000000'")
	case "bsdtar":
		image, _ := os.ReadFile(os.Args[2])
		if strings.HasSuffix(args, "boot/linux26") {
			fmt.Printf("kernel of %s", image)
			break
		}
		if os.Getenv("PXE_FAKE_FAIL") != "" {
			os.Exit(1)
		}
		fmt.Printf("\x28\xb5\x2f\xfdinitrd of %s", image)
	case "zstd":
		packed, _ := os.ReadFile(os.Args[2])
		os.Stdout.Write(packed[4:])
	}
	os.Exit(0)
}

type proxmoxFixture struct{ media, image, jobs, log string }

func newProxmoxFixture(t *testing.T) proxmoxFixture {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	bin, data := t.TempDir(), t.TempDir()
	for _, name := range []string{"xorriso", "bsdtar", "zstd"} {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if err = os.WriteFile(filepath.Join(bin, name), binary, 0700); err != nil {
			t.Fatal(err)
		}
	}
	f := proxmoxFixture{media: filepath.Join(data, "media", "pve"), jobs: filepath.Join(data, "jobs"), log: filepath.Join(bin, "log")}
	f.image = filepath.Join(f.media, "image.iso")
	if err = os.MkdirAll(f.media, 0700); err != nil {
		t.Fatal(err)
	}
	f.replaceISO(t, "iso-1")
	t.Setenv("PATH", bin)
	t.Setenv("PXE_FAKE_TOOLS", f.log)
	return f
}
func (f proxmoxFixture) replaceISO(t *testing.T, content string) {
	t.Helper()
	if err := os.WriteFile(f.image, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}
func (f proxmoxFixture) prepare(id string) error {
	return prepareProxmoxNative(context.Background(), f.image, filepath.Join(f.jobs, id), "http://pxe.example.test/seed/"+id)
}
func (f proxmoxFixture) builds(t *testing.T) int {
	t.Helper()
	log, err := os.ReadFile(f.log)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(log), "boot/initrd.img")
}
func (f proxmoxFixture) check(t *testing.T, id, iso string) {
	t.Helper()
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(f.jobs, id, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	z, err := gzip.NewReader(bytes.NewReader(read("initrd.img")))
	if err != nil {
		t.Fatal(err)
	}
	initrd, err := io.ReadAll(z)
	if err != nil || string(initrd) != "initrd of "+iso || string(read("vmlinuz")) != "kernel of "+iso || string(read("proxmox.iso")) != iso {
		t.Fatalf("wrong files for %s: %q %v", id, initrd, err)
	}
}

func TestProxmoxBootFilesAreBuiltOncePerISO(t *testing.T) {
	f := newProxmoxFixture(t)
	for _, id := range []string{"one", "two"} {
		if err := f.prepare(id); err != nil {
			t.Fatal(err)
		}
		f.check(t, id, "iso-1")
	}
	if n := f.builds(t); n != 1 {
		t.Fatalf("built %d times", n)
	}
	f.replaceISO(t, "another iso")
	if err := f.prepare("three"); err != nil {
		t.Fatal(err)
	}
	f.check(t, "three", "another iso")
	f.check(t, "one", "iso-1")
	if n := f.builds(t); n != 2 {
		t.Fatalf("replaced ISO: built %d times", n)
	}
	if caches, _ := filepath.Glob(filepath.Join(f.media, proxmoxBootPrefix+"*")); len(caches) != 1 {
		t.Fatalf("stale cache kept: %v", caches)
	}
}

func TestConcurrentProxmoxJobsShareOneBuild(t *testing.T) {
	f := newProxmoxFixture(t)
	errs := make([]error, 6)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() { defer wg.Done(); errs[i] = f.prepare(fmt.Sprint("job", i)) }()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
		f.check(t, fmt.Sprint("job", i), "iso-1")
	}
	if n := f.builds(t); n != 1 {
		t.Fatalf("built %d times", n)
	}
}

func TestInterruptedProxmoxBuildIsIgnored(t *testing.T) {
	f := newProxmoxFixture(t)
	// Left by a killed process, then by a build that fails after the kernel.
	partial := filepath.Join(f.media, proxmoxBootPrefix+"tmp-1")
	if err := os.MkdirAll(partial, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(partial, "vmlinuz"), []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PXE_FAKE_FAIL", "1")
	if f.prepare("broken") == nil {
		t.Fatal("failed extraction accepted")
	}
	if left, _ := filepath.Glob(filepath.Join(f.media, proxmoxBootPrefix+"*")); len(left) != 0 {
		t.Fatalf("partial build kept: %v", left)
	}
	os.Unsetenv("PXE_FAKE_FAIL")
	if err := f.prepare("retry"); err != nil {
		t.Fatal(err)
	}
	f.check(t, "retry", "iso-1")
}

func TestProxmoxBootFilesNeedAJobToken(t *testing.T) {
	f := newProxmoxFixture(t)
	if err := f.prepare("token"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.media, ".ready"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	a := testCatalog(t)
	a.cfg.DataDir = filepath.Dir(f.jobs)
	a.jobs["token"] = &Job{ID: "token", Status: "ready", Image: Release{OS: "pve"}, Expires: time.Now().Add(time.Hour)}
	caches, _ := filepath.Glob(filepath.Join(f.media, proxmoxBootPrefix+"*"))
	if len(caches) != 1 {
		t.Fatalf("expected one cache: %v", caches)
	}
	for _, name := range proxmoxBootFiles {
		w := httptest.NewRecorder()
		a.media(w, httptest.NewRequest("GET", "/media/pve/"+filepath.Base(caches[0])+"/"+name, nil))
		if w.Code != 404 {
			t.Errorf("cached %s is public: %d", name, w.Code)
		}
		w = httptest.NewRecorder()
		a.jobMedia(w, httptest.NewRequest("GET", "/job-media/other/"+name, nil))
		if w.Code != 404 {
			t.Errorf("unknown token got %s: %d", name, w.Code)
		}
		w = httptest.NewRecorder()
		a.jobMedia(w, httptest.NewRequest("GET", "/job-media/token/"+name, nil))
		if w.Code != 200 {
			t.Errorf("%s unavailable to its job: %d", name, w.Code)
		}
	}
}

func TestReplacedISOWithSameSizeAndDateIsRebuilt(t *testing.T) {
	f := newProxmoxFixture(t)
	if err := f.prepare("one"); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(f.image)
	if err != nil {
		t.Fatal(err)
	}
	// Same length and modification time, as a copy that preserves dates would leave.
	f.replaceISO(t, "iso-2")
	if err = os.Chtimes(f.image, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err = f.prepare("two"); err != nil {
		t.Fatal(err)
	}
	f.check(t, "two", "iso-2")
	if n := f.builds(t); n != 2 {
		t.Fatalf("built %d times", n)
	}
}
