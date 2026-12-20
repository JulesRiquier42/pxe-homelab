package server

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	alpineVersion = "v3.25"
	alpineIndex   = "APKINDEX.tar.gz"
	alpineFresh   = 10 * time.Minute // between index revalidations
	alpineRetry   = time.Minute      // same, while the mirror is unreachable
	alpineStall   = 20 * time.Second // abort a transfer that stops progressing
	alpineMaxFile = 256 << 20        // the largest package needed is about 64 MiB
)

// Cached files and transfers in progress never take more than this together.
// A variable for the tests.
var alpineMaxCache int64 = 2 << 30

// Overridden by the tests.
var alpineMirror = "https://dl-cdn.alpinelinux.org/alpine/"

// Only these files can be requested, so the route is not a general proxy.
var alpineRE = regexp.MustCompile(`^` + regexp.QuoteMeta(alpineVersion) + `/(main|community)/(x86_64|aarch64)/(APKINDEX\.tar\.gz|[A-Za-z0-9][A-Za-z0-9._+-]{0,127}\.apk)$`)

type alpineCache struct {
	mu    sync.Mutex
	busy  map[string]chan struct{} // one transfer per file
	fresh map[string]time.Time     // index path to next revalidation
	held  int64                    // room reserved by transfers in progress
}

// Reserve room for a file before writing it. A file of unknown size counts as
// the largest allowed. Replacing a file only needs the difference.
func (a *App) reserveAlpine(path string, size int64) (int64, bool) {
	if size < 0 || size > alpineMaxFile {
		size = alpineMaxFile
	}
	if st, e := os.Stat(path); e == nil {
		size -= st.Size()
	}
	size = max(size, 0)
	c := &a.packages
	c.mu.Lock()
	defer c.mu.Unlock()
	if a.alpineUsage()+c.held+size > alpineMaxCache {
		return 0, false
	}
	c.held += size
	return size, true
}

func (a *App) releaseAlpine(size int64) {
	a.packages.mu.Lock()
	a.packages.held -= size
	a.packages.mu.Unlock()
}

// Serve Alpine packages to the diskless clients, from disk after the first boot.
// apk verifies the signatures. Any error makes the client use the public CDN.
func (a *App) alpine(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/alpine/")
	if (r.Method != "GET" && r.Method != "HEAD") || r.URL.RawQuery != "" || !alpineRE.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(a.cfg.DataDir, "alpine", filepath.FromSlash(name))
	index := strings.HasSuffix(name, "/"+alpineIndex)
	c := &a.packages
	for {
		c.mu.Lock()
		_, e := os.Stat(path)
		if e == nil && (!index || time.Now().Before(c.fresh[path])) {
			c.mu.Unlock()
			break
		}
		if wait := c.busy[path]; wait != nil {
			c.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-r.Context().Done():
				return
			}
		}
		if c.busy == nil {
			c.busy, c.fresh = map[string]chan struct{}{}, map[string]time.Time{}
		}
		done := make(chan struct{})
		c.busy[path] = done
		c.mu.Unlock()

		// The index is validated before use. Packages go straight to the client.
		client := w
		if index {
			client = nil
		}
		truncated, e := a.fetchAlpine(client, name, path)
		c.mu.Lock()
		if index {
			c.fresh[path] = time.Now().Add(alpineFresh)
			if e != nil {
				c.fresh[path] = time.Now().Add(alpineRetry)
			}
		}
		delete(c.busy, path)
		close(done)
		c.mu.Unlock()
		if truncated {
			// The status is already sent. Break the connection so apk sees a failure.
			panic(http.ErrAbortHandler)
		}
		if !index {
			return
		}
		if _, missing := os.Stat(path); missing != nil {
			http.Error(w, "Alpine mirror unavailable", http.StatusBadGateway)
			return
		}
		// Without the mirror, an older index still matches the cached packages.
		break
	}
	f, e := os.Open(path)
	if e != nil {
		http.Error(w, "Alpine package unavailable", http.StatusBadGateway)
		return
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		http.Error(w, "Alpine package unavailable", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// Store one file. With a client, also send it as it arrives, since apk gives up
// after a minute of silence. The transfer continues if that client disconnects.
// The boolean reports a response cut short.
func (a *App) fetchAlpine(w http.ResponseWriter, name, path string) (bool, error) {
	reject := func(e error) (bool, error) {
		if w != nil {
			http.Error(w, "Alpine mirror unavailable", http.StatusBadGateway)
		}
		return false, e
	}
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	stall := time.AfterFunc(alpineStall, cancel)
	defer stall.Stop()
	req, e := http.NewRequestWithContext(ctx, "GET", alpineMirror+name, nil)
	if e != nil {
		return reject(e)
	}
	if st, e := os.Stat(path); e == nil {
		req.Header.Set("If-Modified-Since", st.ModTime().UTC().Format(http.TimeFormat))
	}
	res, e := httpClient.Do(req)
	if e != nil {
		return reject(e)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified && req.Header.Get("If-Modified-Since") != "" {
		return false, nil
	}
	if res.StatusCode != 200 || res.ContentLength > alpineMaxFile {
		return reject(fmt.Errorf("%s: HTTP %d, %d bytes", name, res.StatusCode, res.ContentLength))
	}
	// When the cache is full, a package still reaches the client but is not
	// kept. An index must be stored to be checked, so it fails instead.
	held, store := a.reserveAlpine(path, res.ContentLength)
	if !store && w == nil {
		return reject(fmt.Errorf("package cache is full"))
	}
	var f *os.File
	var sink io.Writer = io.Discard
	if store {
		defer a.releaseAlpine(held)
		if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return reject(e)
		}
		// Only one transfer writes to this name. A later one truncates any leftover.
		tmp := path + ".part"
		f, e = os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
		if e != nil {
			return reject(e)
		}
		defer os.Remove(tmp)
		defer f.Close()
		sink = f
	}
	var control *http.ResponseController
	if w != nil {
		control = http.NewResponseController(w)
		w.Header().Set("Content-Type", "application/octet-stream")
		if res.ContentLength >= 0 {
			w.Header().Set("Content-Length", fmt.Sprint(res.ContentLength))
		}
	}
	buf := make([]byte, 256<<10)
	var total int64
	for e == nil {
		var n int
		stall.Reset(alpineStall)
		n, e = res.Body.Read(buf)
		stall.Stop()
		total += int64(n)
		if total > alpineMaxFile {
			e = fmt.Errorf("%s is too large", name)
			break
		}
		if _, we := sink.Write(buf[:n]); we != nil {
			e = we
			break
		}
		if w != nil && n > 0 {
			_ = control.SetWriteDeadline(time.Now().Add(alpineStall))
			if _, we := w.Write(buf[:n]); we != nil {
				w = nil
			}
		}
	}
	if control != nil {
		_ = control.SetWriteDeadline(time.Time{})
	}
	if e != io.EOF {
		return w != nil, e
	}
	if f == nil {
		return false, nil
	}
	return false, a.storeAlpine(f, path, res.Header.Get("Last-Modified"))
}

// Move a complete transfer into the cache.
func (a *App) storeAlpine(f *os.File, path, modified string) error {
	tmp := f.Name()
	e := f.Sync()
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	if !strings.HasSuffix(path, alpineIndex) {
		return os.Rename(tmp, path)
	}
	current, e := alpinePackages(tmp)
	if e != nil {
		return e
	}
	// Keep the upstream date for the next conditional request.
	if t, e := http.ParseTime(modified); e == nil {
		_ = os.Chtimes(tmp, t, t)
	}
	if e = os.Rename(tmp, path); e != nil {
		return e
	}
	a.pruneAlpine(filepath.Dir(path), current)
	return nil
}

// List the package files of an index. Also rejects an incomplete or unrelated file.
func alpinePackages(path string) (map[string]bool, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	gz, e := gzip.NewReader(f)
	if e != nil {
		return nil, e
	}
	tr := tar.NewReader(gz)
	for {
		h, e := tr.Next()
		if e != nil {
			return nil, fmt.Errorf("invalid Alpine index: %w", e)
		}
		if h.Name == "APKINDEX" {
			break
		}
	}
	names := map[string]bool{}
	var pkg string
	lines := bufio.NewScanner(io.LimitReader(tr, 128<<20))
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		if v, ok := strings.CutPrefix(lines.Text(), "P:"); ok {
			pkg = v
		} else if v, ok := strings.CutPrefix(lines.Text(), "V:"); ok {
			names[pkg+"-"+v+".apk"] = true
		}
	}
	if e = lines.Err(); e == nil && len(names) == 0 {
		e = fmt.Errorf("empty Alpine index")
	}
	return names, e
}

// Drop packages that left the index, and Alpine versions no longer in use.
func (a *App) pruneAlpine(dir string, current map[string]bool) {
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if name := strings.TrimSuffix(f.Name(), ".part"); name != alpineIndex && !current[name] {
			_ = os.Remove(filepath.Join(dir, f.Name()))
		}
	}
	root := filepath.Join(a.cfg.DataDir, "alpine")
	versions, _ := os.ReadDir(root)
	for _, v := range versions {
		if v.Name() != alpineVersion {
			_ = os.RemoveAll(filepath.Join(root, v.Name()))
		}
	}
}

func (a *App) alpineUsage() (total int64) {
	_ = filepath.WalkDir(filepath.Join(a.cfg.DataDir, "alpine"), func(_ string, d fs.DirEntry, e error) error {
		// Transfers in progress are counted by their reservation.
		if e == nil && d.Type().IsRegular() && !strings.HasSuffix(d.Name(), ".part") {
			if info, e := d.Info(); e == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}
