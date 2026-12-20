package server

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func writeFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

// bsdtar reads any archive, so a tar file stands in for the boot ISO. GNU tar
// accepts the same options when bsdtar is not installed.
func testBootISO(t *testing.T, names ...string) []byte {
	t.Helper()
	if _, err := exec.LookPath("bsdtar"); err != nil {
		gnu, err := exec.LookPath("tar")
		if err != nil {
			t.Skip("requires bsdtar or tar")
		}
		bin := t.TempDir()
		if err := os.Symlink(gnu, filepath.Join(bin, "bsdtar")); err != nil {
			t.Skip("requires bsdtar:", err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, name := range names {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(name))}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "probe")
	if err := os.WriteFile(path, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if list, err := exec.Command("bsdtar", "-tf", path).Output(); err != nil || bytes.Contains(list, []byte("\r")) {
		t.Skip("requires a bsdtar with Unix line endings")
	}
	return b.Bytes()
}

func readyJob(t *testing.T, a *App, r Release, approval string) string {
	t.Helper()
	if _, err := a.beginJob(testPlan(r), approval); err != nil {
		t.Fatal(err)
	}
	j := waitForJob(t, a)
	delete(a.jobs, j.ID)
	return installer(j.Plan, j.Image, a.cfg.BaseURL, j.ID).Args
}

func TestRockyServesMatchingInstallerImage(t *testing.T) {
	boot := []string{"images/pxeboot/vmlinuz", "images/pxeboot/initrd.img"}
	for _, withStage2 := range []bool{true, false} {
		names := boot
		if withStage2 {
			names = append(names[:2:2], "images/install.img")
		}
		iso := testBootISO(t, names...)
		var hits atomic.Int32
		mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); w.Write(iso) }))
		a := testCatalog(t)
		r := Release{ID: "rocky-10-amd64", Name: "Rocky Linux", OS: "rocky", Version: "10", Arch: "amd64", Repo: "https://example.test/os/",
			URL: mirror.URL + "/boot.iso", SHA256: fmt.Sprintf("%x", sha256.Sum256(iso))}
		a.catalog[r.ID] = r
		args := readyJob(t, a, r, r.SHA256)
		mirror.Close()
		dir := mediaDir(a.cfg.DataDir, r.ID)
		base := "http://pxe.example.test/media/" + r.ID + "/boot"
		if strings.Contains(args, " inst.stage2="+base+" ") != withStage2 || !strings.Contains(args, "inst.repo="+r.Repo) {
			t.Fatalf("stage2 %v: %s", withStage2, args)
		}
		if regularFile(imagePath(dir, r)) == withStage2 {
			t.Fatalf("stage2 %v: unexpected ISO state", withStage2)
		}
		if withStage2 {
			b, err := os.ReadFile(filepath.Join(dir, "boot/images/install.img"))
			if err != nil || string(b) != "images/install.img" {
				t.Fatalf("wrong installer image: %q %v", b, err)
			}
		}
		// The cache stays usable without the ISO and without the mirror.
		again := readyJob(t, a, r, "")
		if !a.isLocal(r) || hits.Load() != 1 || strings.Contains(again, "inst.stage2=") != withStage2 {
			t.Fatalf("cached release is no longer usable after %d downloads: %s", hits.Load(), again)
		}
	}
}

func TestImportedRockyKeepsItsISO(t *testing.T) {
	a := testCatalog(t)
	r := Release{ID: "custom-1", Name: "Rocky Linux", OS: "rocky", Version: "10", Arch: "amd64", Repo: "https://example.test/os/"}
	dir := mediaDir(a.cfg.DataDir, r.ID)
	iso := testBootISO(t, "images/pxeboot/vmlinuz", "images/pxeboot/initrd.img", "images/install.img")
	writeFiles(t, dir, "image.iso")
	if err := os.WriteFile(imagePath(dir, r), iso, 0600); err != nil {
		t.Fatal(err)
	}
	a.local[r.ID] = r
	if args := readyJob(t, a, r, ""); !strings.Contains(args, "inst.stage2=") {
		t.Fatal(args)
	}
	if !regularFile(imagePath(dir, r)) {
		t.Fatal("imported ISO was deleted")
	}
}

func TestEarlierCachesNeedNoDownload(t *testing.T) {
	a := testCatalog(t)
	debian, _, hits := testMirror(t)
	rocky := Release{ID: "rocky-10-amd64", Name: "Rocky Linux", OS: "rocky", Version: "10", Arch: "amd64", Repo: "https://example.test/os/",
		URL: "https://example.test/boot.iso", SHA256: strings.Repeat("a", 64)}
	for _, r := range []Release{debian, rocky} {
		dir := mediaDir(a.cfg.DataDir, r.ID)
		writeFiles(t, dir, "image.iso", ".ready", "boot/linux", "boot/initrd.gz", "boot/vmlinuz", "boot/initrd.img")
		a.local[r.ID] = r
		if args := readyJob(t, a, r, ""); strings.Contains(args, "inst.stage2") {
			t.Fatal("stage2 offered without an installer image: " + args)
		}
		if !regularFile(filepath.Join(dir, "image.iso")) {
			t.Fatal("existing ISO deleted")
		}
	}
	if hits.Load() != 0 {
		t.Fatal("existing cache downloaded again")
	}
}

func TestNetbootDownloadIsVerifiedAndMeasured(t *testing.T) {
	a := testCatalog(t)
	r, _, _ := testMirror(t)
	dir := mediaDir(a.cfg.DataDir, r.ID)
	j := Job{Status: "preparing", Image: r, Expires: time.Now().Add(time.Hour)}
	writeFiles(t, dir, "boot/linux", "boot/initrd.gz.part")
	for name, size := range map[string]int64{"boot/linux": 12 << 20, "boot/initrd.gz.part": 3 << 20} {
		if err := os.Truncate(filepath.Join(dir, name), size); err != nil {
			t.Fatal(err)
		}
	}
	if mib, ok := a.downloadProgress(j); !ok || mib != 15 {
		t.Fatalf("progress %d %v", mib, ok)
	}
	r.InitrdSHA = strings.Repeat("0", 64)
	if a.ensureMedia(r, true) == nil || a.isLocal(r) {
		t.Fatal("accepted an initrd with the wrong checksum")
	}
	r.InitrdSHA = ""
	if a.ensureMedia(r, true) == nil || a.isLocal(r) {
		t.Fatal("accepted an initrd without a checksum")
	}
}
