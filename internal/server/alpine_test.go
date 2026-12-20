package server

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// A signed index is two gzip members: the signature, then the content.
func testAlpineIndex(packages ...string) []byte {
	var out bytes.Buffer
	var text string
	for _, p := range packages {
		name, version, _ := strings.Cut(p, " ")
		text += "C:Q1abc=\nP:" + name + "\nV:" + version + "\nA:x86_64\n\n"
	}
	for i, file := range []struct{ name, body string }{{".SIGN.RSA.test.rsa.pub", "signature"}, {"APKINDEX", text}} {
		gz := gzip.NewWriter(&out)
		tw := tar.NewWriter(gz)
		_ = tw.WriteHeader(&tar.Header{Name: file.name, Mode: 0644, Size: int64(len(file.body))})
		_, _ = io.WriteString(tw, file.body)
		if i == 0 {
			_ = tw.Flush()
		} else {
			_ = tw.Close()
		}
		_ = gz.Close()
	}
	return out.Bytes()
}

type alpineUpstream struct {
	sync.Mutex
	hits     map[string]int
	files    map[string][]byte
	modified time.Time
	down     bool
	truncate bool
	gate     chan struct{}
}

func (u *alpineUpstream) count(path string) int {
	u.Lock()
	defer u.Unlock()
	return u.hits[path]
}

func (u *alpineUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	u.Lock()
	u.hits[r.URL.Path]++
	body, ok := u.files[r.URL.Path]
	modified, down, truncate, gate := u.modified, u.down, u.truncate, u.gate
	u.Unlock()
	if gate != nil {
		<-gate
	}
	switch {
	case down:
		http.Error(w, "down", 503)
	case !ok:
		http.NotFound(w, r)
	case truncate:
		w.Header().Set("Content-Length", fmt.Sprint(len(body)+10))
		_, _ = w.Write(body)
	default:
		http.ServeContent(w, r, "", modified, bytes.NewReader(body))
	}
}

const (
	testRepo = "/v3.25/main/x86_64/"
	testPkg  = testRepo + "gtk+3.0-3.24.52-r0.apk"
)

func testAlpine(t *testing.T) (*App, *httptest.Server, *alpineUpstream) {
	t.Helper()
	up := &alpineUpstream{hits: map[string]int{}, modified: time.Now().Add(-time.Hour), files: map[string][]byte{
		testRepo + alpineIndex: testAlpineIndex("gtk+3.0 3.24.52-r0"),
		testPkg:                []byte("package"),
	}}
	mirror := httptest.NewServer(up)
	t.Cleanup(mirror.Close)
	original := alpineMirror
	alpineMirror = mirror.URL + "/"
	t.Cleanup(func() { alpineMirror = original })
	a := testCatalog(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/alpine/", a.alpine)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return a, server, up
}

func alpineGet(server *httptest.Server, path string) (int, string, error) {
	res, e := http.Get(server.URL + "/alpine" + path)
	if e != nil {
		return 0, "", e
	}
	defer res.Body.Close()
	b, e := io.ReadAll(res.Body)
	return res.StatusCode, string(b), e
}

func TestAlpinePackagesAreFetchedOnce(t *testing.T) {
	_, server, up := testAlpine(t)
	gate := make(chan struct{})
	up.gate = gate
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if code, body, e := alpineGet(server, testPkg); code != 200 || body != "package" || e != nil {
				t.Errorf("got %d %q %v", code, body, e)
			}
		}()
	}
	waitUntil(t, func() bool { return up.count(testPkg) > 0 })
	close(gate)
	wg.Wait()
	up.Lock()
	up.down = true
	up.Unlock()
	if code, body, _ := alpineGet(server, testPkg); code != 200 || body != "package" || up.count(testPkg) != 1 {
		t.Fatalf("cache not used: %d %q, %d transfers", code, body, up.count(testPkg))
	}
}

func TestAlpineRejectsOtherRequests(t *testing.T) {
	a, _, up := testAlpine(t)
	for _, target := range []string{
		"GET " + testPkg + "?x=1", "POST " + testPkg, "GET /v3.24/main/x86_64/a-1-r0.apk", "GET /v3.25/testing/x86_64/a-1-r0.apk",
		"GET /v3.25/main/armv7/a-1-r0.apk", "GET /v3.25/main/x86_64/", "GET /v3.25/main/x86_64/latest.txt", "GET /v3.25/main/x86_64/.a.apk",
		"GET /v3.25/main/x86_64/..%2f..%2fa.apk", "GET /v3.25/main/x86_64/a%5cb.apk", "GET /v3.25/main/x86_64/a.apk%0a", "GET //example.test/a.apk",
		"GET /https://example.test/v3.25/main/x86_64/a-1-r0.apk", "GET " + testPkg + ".part",
	} {
		method, path, _ := strings.Cut(target, " ")
		w := httptest.NewRecorder()
		a.alpine(w, httptest.NewRequest(method, "/alpine"+path, nil))
		if w.Code != 404 {
			t.Errorf("%s: %d", target, w.Code)
		}
	}
	if len(up.hits) != 0 {
		t.Fatalf("mirror contacted: %v", up.hits)
	}
}

func TestAlpineErrorsAreNotCached(t *testing.T) {
	a, server, up := testAlpine(t)
	if code, _, _ := alpineGet(server, testRepo+"missing-1-r0.apk"); code != 502 {
		t.Fatalf("missing package returned %d", code)
	}
	up.Lock()
	up.down = true
	up.Unlock()
	for _, path := range []string{testPkg, testRepo + alpineIndex} {
		if code, _, _ := alpineGet(server, path); code != 502 {
			t.Fatalf("%s: %d while the mirror is down", path, code)
		}
	}
	up.Lock()
	up.down, up.truncate = false, true
	up.Unlock()
	if _, _, e := alpineGet(server, testPkg); e == nil {
		t.Fatal("incomplete package looked complete")
	}
	up.Lock()
	up.truncate = false
	up.files[testRepo+alpineIndex] = []byte("<html>captive portal</html>")
	up.Unlock()
	if code, _, _ := alpineGet(server, testRepo+alpineIndex); code != 502 {
		t.Fatalf("invalid index returned %d", code)
	}
	if n := a.alpineUsage(); n != 0 {
		t.Fatalf("%d bytes cached after errors", n)
	}
	if code, body, e := alpineGet(server, testPkg); code != 200 || body != "package" || e != nil {
		t.Fatalf("no recovery: %d %q %v", code, body, e)
	}
}

func TestAlpineIndexRefreshPrunesPackages(t *testing.T) {
	a, server, up := testAlpine(t)
	index := testRepo + alpineIndex
	old := string(up.files[index])
	expire := func() {
		a.packages.mu.Lock()
		clear(a.packages.fresh)
		a.packages.mu.Unlock()
	}
	get := func(want string, hits int) {
		t.Helper()
		if code, body, e := alpineGet(server, index); code != 200 || body != want || e != nil || up.count(index) != hits {
			t.Fatalf("index: %d, same content %v, %v, %d requests", code, body == want, e, up.count(index))
		}
	}
	get(old, 1)
	get(old, 1)
	_, _, _ = alpineGet(server, testPkg)
	expire()
	get(old, 2) // 304
	file := filepath.Join(a.cfg.DataDir, "alpine", filepath.FromSlash(testPkg))
	if _, e := os.Stat(file); e != nil {
		t.Fatal("current package removed")
	}
	expire()
	up.Lock()
	up.down = true
	up.Unlock()
	get(old, 3) // stale
	get(old, 3) // without asking the mirror each time
	previous := filepath.Join(a.cfg.DataDir, "alpine", "v3.24")
	if e := os.MkdirAll(previous, 0700); e != nil {
		t.Fatal(e)
	}
	expire()
	up.Lock()
	up.down, up.modified = false, time.Now()
	up.files[index] = testAlpineIndex("gtk+3.0 3.24.53-r0")
	up.Unlock()
	get(string(testAlpineIndex("gtk+3.0 3.24.53-r0")), 4)
	for _, path := range []string{file, previous} {
		if _, e := os.Stat(path); !os.IsNotExist(e) {
			t.Errorf("%s kept: %v", path, e)
		}
	}
}

func TestAlpineVersionMatchesBootFiles(t *testing.T) {
	gui, _ := clientFiles.ReadFile("client/local.start")
	pi, _ := piFiles.ReadFile("pi/local.start")
	install, e := os.ReadFile("../../deploy/install.sh")
	if e != nil {
		t.Fatal(e)
	}
	for name, text := range map[string]string{"client": string(gui), "pi": string(pi), "install.sh": string(install)} {
		if !strings.Contains(text, "/alpine/"+alpineVersion+"/") || strings.Count(text, "alpine/v") != strings.Count(text, "alpine/"+alpineVersion+"/") {
			t.Errorf("%s uses another Alpine version", name)
		}
		if strings.Contains(text, "allow-untrusted") {
			t.Errorf("%s skips signature checks", name)
		}
	}
}

func TestAlpineCacheNeverExceedsItsLimit(t *testing.T) {
	a, server, up := testAlpine(t)
	original := alpineMaxCache
	t.Cleanup(func() { alpineMaxCache = original })
	index := testAlpineIndex("a 1-r0", "b 1-r0", "c 1-r0")
	alpineMaxCache = int64(len(index)) + 2*100
	up.Lock()
	up.files[testRepo+alpineIndex] = index
	for _, name := range []string{"a-1-r0.apk", "b-1-r0.apk", "c-1-r0.apk"} {
		up.files[testRepo+name] = bytes.Repeat([]byte(name[:1]), 100)
	}
	up.Unlock()
	if code, _, _ := alpineGet(server, testRepo+alpineIndex); code != 200 {
		t.Fatal("index not served")
	}
	var wg sync.WaitGroup
	for _, name := range []string{"a-1-r0.apk", "b-1-r0.apk", "c-1-r0.apk"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// A full cache still serves the package.
			if code, body, e := alpineGet(server, testRepo+name); code != 200 || len(body) != 100 || e != nil {
				t.Errorf("%s: %d %d %v", name, code, len(body), e)
			}
		}()
	}
	wg.Wait()
	if used := a.alpineUsage(); used > alpineMaxCache {
		t.Fatalf("cache uses %d bytes, limit %d", used, alpineMaxCache)
	}
	stored, _ := filepath.Glob(filepath.Join(a.cfg.DataDir, "alpine", "v3.25", "main", "x86_64", "*.apk"))
	if len(stored) != 2 || a.packages.held != 0 {
		t.Fatalf("stored %v, %d bytes still reserved", stored, a.packages.held)
	}
}

func TestAlpineIndexCountsTowardsTheLimit(t *testing.T) {
	a, server, _ := testAlpine(t)
	original := alpineMaxCache
	t.Cleanup(func() { alpineMaxCache = original })
	alpineMaxCache = 10
	// The client then falls back to the public mirror.
	if code, _, _ := alpineGet(server, testRepo+alpineIndex); code != http.StatusBadGateway {
		t.Fatalf("index over the limit returned %d", code)
	}
	if used := a.alpineUsage(); used > alpineMaxCache {
		t.Fatalf("cache uses %d bytes, limit %d", used, alpineMaxCache)
	}
}
