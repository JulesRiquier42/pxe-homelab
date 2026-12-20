package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDerive(t *testing.T) {
	key, err := derive("test-password", []byte("test-salt"), legacyIterations)
	if err != nil {
		t.Fatal(err)
	}
	got := fmtHex(key)
	want := "69b53dd0771ecdab06c70c925cdd75b87a4735fb3281509d3f35702cd9db9a91"
	if got != want {
		t.Fatalf("PBKDF2 mismatch: %s", got)
	}
}
func fmtHex(b []byte) string {
	const digits = "0123456789abcdef"
	s := make([]byte, len(b)*2)
	for i, v := range b {
		s[2*i] = digits[v>>4]
		s[2*i+1] = digits[v&15]
	}
	return string(s)
}
func TestValidation(t *testing.T) {
	base := Plan{Host: "node1", Domain: "home.arpa", User: "admin", Password: "a-long-test-password", Disk: "/dev/nvme0n1", Confirm: "ERASE"}
	p := base
	if e := validatePlan(&p, "debian"); e != nil {
		t.Fatal(e)
	}
	if p.Password != "" || !strings.HasPrefix(p.Hash, "$6$") {
		t.Fatal("password was not hashed")
	}
	for _, change := range []func(*Plan){
		func(p *Plan) { p.Host = "x;reboot" }, func(p *Plan) { p.Disk = "/dev/sda;reboot" },
		func(p *Plan) { p.Confirm = "" }, func(p *Plan) { p.CIDR = "bad" }, func(p *Plan) { p.MAC = "invalid" },
	} {
		p = base
		change(&p)
		if validatePlan(&p, "debian") == nil {
			t.Fatalf("accepted invalid plan: %+v", p)
		}
	}
	p = base
	if validatePlan(&p, "pve") == nil {
		t.Fatal("Proxmox accepted DHCP")
	}
}
func TestSeedsAndBoot(t *testing.T) {
	p := Plan{Host: "node", Domain: "home.arpa", User: "admin", Hash: "$6$salt$hash", Disk: "/dev/sda", CIDR: "192.0.2.30/24", Gateway: "192.0.2.1", DNS: "192.0.2.1", Email: "admin@example.com"}
	for _, osName := range []string{"debian", "ubuntu", "arch", "rocky", "pve", "pbs"} {
		seed := seedFor(p, osName, "http://192.0.2.10:8080", "abc")
		if seed == "" || !strings.Contains(seed, "node") {
			t.Fatalf("missing seed for %s", osName)
		}
		if osName == "arch" && !strings.Contains(seed, "'$6$salt$hash'") {
			t.Fatal("shell hash not quoted")
		}
		boot := bootScript(p, Release{ID: "test", OS: osName, Repo: "https://example.com/"}, "http://192.0.2.10:8080", "abc")
		if !strings.HasPrefix(boot, "#!ipxe") {
			t.Fatal(osName)
		}
	}
}
func TestChecksums(t *testing.T) {
	hash := strings.Repeat("a", 64)
	for _, line := range []string{hash + " *file.iso", "SHA256 (file.iso) = " + hash} {
		if checksumFor(line, "file.iso") != hash {
			t.Fatal(line)
		}
	}
	if checksumFor(hash+" other.iso", "file.iso") != "" {
		t.Fatal("wrong checksum accepted")
	}
}
func TestAuthAndBootGuards(t *testing.T) {
	a := &App{cfg: Config{BaseURL: "http://192.0.2.10:8080"}, credential: makeCredential("test-password-long"), sessions: map[string]time.Time{}, codes: map[string]codeEntry{}, jobs: map[string]*Job{}, catalog: map[string]Release{}, local: map[string]Release{}, attempts: map[string][]time.Time{}, watchers: map[chan Event]bool{}}
	req := httptest.NewRequest("GET", "/api/state", nil)
	w := httptest.NewRecorder()
	a.api(w, req)
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	req = httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"password":"test-password-long"}`))
	req.Header.Set("X-PXE-Request", "1")
	w = httptest.NewRecorder()
	a.api(w, req)
	if w.Code != 200 || len(w.Result().Cookies()) != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	req = httptest.NewRequest("POST", "/api/jobs", strings.NewReader("{}"))
	req.AddCookie(w.Result().Cookies()[0])
	w = httptest.NewRecorder()
	a.api(w, req)
	if w.Code != 403 {
		t.Fatal("CSRF guard", w.Code)
	}
	req = httptest.NewRequest("POST", "/boot/open?arch=x86_64", strings.NewReader("code=INVALID"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	a.boot(w, req)
	if !strings.Contains(w.Body.String(), "Invalid") {
		t.Fatal(w.Body.String())
	}
	req = httptest.NewRequest("GET", "/seed/nope", nil)
	w = httptest.NewRecorder()
	a.seed(w, req)
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
}
func TestLiveCatalog(t *testing.T) {
	if os.Getenv("PXE_LIVE_TEST") != "1" {
		t.Skip("requires official mirrors")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rs, errs := latestCatalog(ctx)
	b, _ := json.MarshalIndent(rs, "", "  ")
	t.Log(string(b))
	for _, e := range errs {
		t.Log("warning:", e)
	}
	found := map[string]bool{}
	for _, r := range rs {
		found[r.OS+"-"+r.Arch] = true
	}
	for _, id := range []string{"debian-amd64", "debian-arm64", "ubuntu-amd64", "ubuntu-arm64", "arch-amd64", "rocky-amd64", "rocky-arm64", "pve-amd64", "pbs-amd64", "raspios-arm64", "ubuntu-pi-arm64"} {
		if !found[id] {
			t.Errorf("missing %s", id)
		}
	}
}

func TestReportStages(t *testing.T) {
	a := &App{jobs: map[string]*Job{"test": {ID: "test", Host: "node", Status: "started", Expires: time.Now().Add(time.Hour)}}, watchers: map[chan Event]bool{}}
	for _, stage := range []string{"partition", "packages", "bootloader", "finalizing", "finish"} {
		w := httptest.NewRecorder()
		a.report(w, httptest.NewRequest("GET", "/report/test/"+stage, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d", stage, w.Code)
		}
	}
	if a.jobs["test"].Status != "finished" {
		t.Fatal("finish not recorded")
	}
}
