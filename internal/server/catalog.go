package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Release struct {
	Format    string `json:"format,omitempty"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	Version   string `json:"version"`
	URL       string `json:"url"`
	SHA256    string `json:"sha256"`
	KernelSHA string `json:"kernelSha,omitempty"`
	InitrdSHA string `json:"initrdSha,omitempty"`
	KernelURL string `json:"kernelUrl,omitempty"`
	InitrdURL string `json:"initrdUrl,omitempty"`
	Repo      string `json:"repo,omitempty"`
}

var httpClient = &http.Client{Timeout: 3 * time.Hour, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) > 8 || r.URL.Scheme != "https" {
		return fmt.Errorf("redirect refused")
	}
	return nil
}}

func fetchText(ctx context.Context, u string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "GET", u, nil)
	if e != nil {
		return "", e
	}
	res, e := httpClient.Do(req)
	if e != nil {
		return "", e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("%s: HTTP %d", u, res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	return string(b), e
}

// LTS series are the April releases of even years.
func isUbuntuLTS(series string) bool {
	return len(series) == 5 && strings.HasSuffix(series, ".04") && (series[1]-'0')%2 == 0
}

// latestPoint returns the highest version listed between prefix and suffix.
// SHA256SUMS keeps 26.04 next to 26.04.1, so the first match is not the newest.
func latestPoint(sums, prefix, suffix string) string {
	best := ""
	for _, m := range regexp.MustCompile(regexp.QuoteMeta(prefix)+`([0-9]+(?:\.[0-9]+)*)`+regexp.QuoteMeta(suffix)).FindAllStringSubmatch(sums, -1) {
		if best == "" || newerVersion(m[1], best) {
			best = m[1]
		}
	}
	return best
}
func newerVersion(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		var m, n int
		fmt.Sscan(x[i], &m)
		fmt.Sscan(y[i], &n)
		if m != n {
			return m > n
		}
	}
	return len(x) > len(y)
}
func releaseID(osName, version, arch string) string {
	return osName + "-" + strings.ReplaceAll(strings.ToLower(version), ".", "-") + "-" + arch
}
func checksumFor(s, name string) string {
	for _, line := range strings.Split(s, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && regexp.MustCompile(`^[a-fA-F0-9]{64}$`).MatchString(f[0]) {
			return strings.ToLower(f[0])
		}
		if strings.Contains(line, "("+name+")") {
			m := regexp.MustCompile(`(?i)[a-f0-9]{64}`).FindString(line)
			if m != "" {
				return strings.ToLower(m)
			}
		}
	}
	return ""
}

// source collects the results of one publisher. Every goroutine owns its source,
// and results are merged in a fixed order once all of them are done.
type source struct {
	ctx  context.Context
	out  []Release
	errs []string
}

func (s *source) warn(message string) { s.errs = append(s.errs, message) }
func (s *source) add(r Release) {
	if r.SHA256 != "" {
		s.out = append(s.out, r)
	} else {
		s.warn(r.Name + " " + r.Arch + ": checksum absent")
	}
}

// gather runs the lookups concurrently, then appends their results in argument order.
func (s *source) gather(lookups ...func(*source)) {
	parts := make([]source, len(lookups))
	var wg sync.WaitGroup
	for i, lookup := range lookups {
		parts[i].ctx = s.ctx
		wg.Add(1)
		go func() { defer wg.Done(); lookup(&parts[i]) }()
	}
	wg.Wait()
	for _, part := range parts {
		s.out = append(s.out, part.out...)
		s.errs = append(s.errs, part.errs...)
	}
}

func latestCatalog(ctx context.Context) ([]Release, []string) {
	s := &source{ctx: ctx}
	s.gather(
		func(s *source) { s.debian("amd64") },
		func(s *source) { s.debian("arm64") },
		(*source).ubuntu,
		(*source).archLinux,
		(*source).rocky,
		(*source).proxmox,
		(*source).raspios,
	)
	sort.SliceStable(s.out, func(i, j int) bool { return s.out[i].Name+s.out[i].Arch < s.out[j].Name+s.out[j].Arch })
	return s.out, s.errs
}

func (s *source) debian(a string) {
	// Debian's current ISO and netboot artifacts share the stable suite.
	dir := "https://cdimage.debian.org/debian-cd/current/" + a + "/iso-cd/"
	sums, e := fetchText(s.ctx, dir+"SHA256SUMS")
	if e != nil {
		s.warn("Debian " + a + ": " + e.Error())
		return
	}
	name := regexp.MustCompile(`debian-[0-9.]+-` + a + `-netinst\.iso`).FindString(sums)
	if name == "" {
		s.warn("Debian " + a + ": ISO introuvable")
		return
	}
	netbase := "https://deb.debian.org/debian/dists/stable/main/installer-" + a + "/current/images/netboot/debian-installer/" + a + "/"
	netSums, e := fetchText(s.ctx, "https://deb.debian.org/debian/dists/stable/main/installer-"+a+"/current/images/SHA256SUMS")
	if e != nil {
		s.warn("Debian netboot " + a + ": " + e.Error())
		return
	}
	kernelSHA := checksumFor(netSums, "./netboot/debian-installer/"+a+"/linux")
	initrdSHA := checksumFor(netSums, "./netboot/debian-installer/"+a+"/initrd.gz")
	if kernelSHA == "" || initrdSHA == "" {
		s.warn("Debian netboot " + a + ": sommes absentes")
		return
	}

	s.add(Release{ID: releaseID("debian", strings.TrimSuffix(strings.TrimPrefix(name, "debian-"), "-"+a+"-netinst.iso"), a), Name: "Debian", OS: "debian", Arch: a, Version: strings.TrimSuffix(strings.TrimPrefix(name, "debian-"), "-"+a+"-netinst.iso"), URL: dir + name, SHA256: checksumFor(sums, name), KernelURL: netbase + "linux", InitrdURL: netbase + "initrd.gz", KernelSHA: kernelSHA, InitrdSHA: initrdSHA})
}

func (s *source) ubuntu() {
	index, e := fetchText(s.ctx, "https://releases.ubuntu.com/")
	if e != nil {
		s.warn("Ubuntu: " + e.Error())
		return
	}
	for _, v := range recent(index, `href="([0-9]{2}\.[0-9]{2})/"`, 16) {
		if isUbuntuLTS(v) {
			s.gather(func(s *source) { s.ubuntuImages(v, "amd64") }, func(s *source) { s.ubuntuImages(v, "arm64") })
			return
		}
	}
	s.warn("Ubuntu: LTS introuvable")
}

func (s *source) ubuntuImages(v, a string) {
	dir := "https://releases.ubuntu.com/" + v + "/"
	if a == "arm64" {
		dir = "https://cdimage.ubuntu.com/releases/" + v + "/release/"
	}
	sums, e := fetchText(s.ctx, dir+"SHA256SUMS")
	if e != nil {
		s.warn("Ubuntu " + a + ": " + e.Error())
		return
	}
	suffix := "-live-server-" + a + ".iso"
	if version := latestPoint(sums, "ubuntu-", suffix); version != "" {
		name := "ubuntu-" + version + suffix
		s.add(Release{ID: releaseID("ubuntu", version, a), Name: "Ubuntu Server", OS: "ubuntu", Arch: a, Version: version, URL: dir + name, SHA256: checksumFor(sums, name)})
	} else {
		s.warn("Ubuntu " + a + ": ISO introuvable")
	}
	// The Pi image is listed next to the arm64 ISO.
	suffix = "-preinstalled-server-arm64+raspi.img.xz"
	if version := latestPoint(sums, "ubuntu-", suffix); a == "arm64" && version != "" {
		name := "ubuntu-" + version + suffix
		s.add(Release{ID: releaseID("ubuntu-pi", version, a), Name: "Ubuntu Server pour Pi", OS: "ubuntu-pi", Arch: a, Version: version, URL: dir + name, SHA256: checksumFor(sums, name), Format: "raw-xz"})
	}
}

func (s *source) archLinux() {
	archDir := "https://geo.mirror.pkgbuild.com/iso/latest/"
	sums, e := fetchText(s.ctx, archDir+"sha256sums.txt")
	if e != nil {
		s.warn("Arch: " + e.Error())
	} else {
		n := regexp.MustCompile(`archlinux-[0-9.]+-x86_64\.iso`).FindString(sums)
		if n != "" {
			s.add(Release{ID: releaseID("arch", strings.TrimSuffix(strings.TrimPrefix(n, "archlinux-"), "-x86_64.iso"), "amd64"), Name: "Arch Linux", OS: "arch", Arch: "amd64", Version: strings.TrimSuffix(strings.TrimPrefix(n, "archlinux-"), "-x86_64.iso"), URL: archDir + n, SHA256: checksumFor(sums, n)})
		} else {
			s.warn("Arch: ISO introuvable")
		}
	}
}

func (s *source) rocky() {
	rocky, e := fetchText(s.ctx, "https://download.rockylinux.org/pub/rocky/")
	if e != nil {
		s.warn("Rocky: " + e.Error())
	} else {
		majors := regexp.MustCompile(`href="([0-9]+)/"`).FindAllStringSubmatch(rocky, -1)
		sort.Slice(majors, func(i, j int) bool {
			var x, y int
			fmt.Sscan(majors[i][1], &x)
			fmt.Sscan(majors[j][1], &y)
			return x > y
		})
		if len(majors) > 0 {
			v := majors[0][1]
			s.gather(func(s *source) { s.rockyISO(v, "amd64", "x86_64") }, func(s *source) { s.rockyISO(v, "arm64", "aarch64") })
		}
	}
}

func (s *source) rockyISO(v, arch, machine string) {
	dir := "https://download.rockylinux.org/pub/rocky/" + v + "/isos/" + machine + "/"
	page, e := fetchText(s.ctx, dir)
	if e != nil {
		s.warn("Rocky " + arch + ": " + e.Error())
		return
	}
	n := regexp.MustCompile(`Rocky-` + v + `-latest-` + machine + `-boot\.iso`).FindString(page)
	if n == "" {
		s.warn("Rocky " + arch + ": ISO introuvable")
		return
	}
	sum, e := fetchText(s.ctx, dir+n+".CHECKSUM")
	if e != nil {
		s.warn("Rocky: " + e.Error())
		return
	}
	s.add(Release{ID: releaseID("rocky", v, arch), Name: "Rocky Linux", OS: "rocky", Arch: arch, Version: v, URL: dir + n, SHA256: checksumFor(sum, n), Repo: "https://download.rockylinux.org/pub/rocky/" + v + "/BaseOS/" + machine + "/os/"})
}

func (s *source) proxmox() {
	prox, e := fetchText(s.ctx, "https://enterprise.proxmox.com/iso/")
	if e != nil {
		s.warn("Proxmox: " + e.Error())
	} else {
		re := regexp.MustCompile(`(?s)<span class="filename">([^<]+\.iso)</span>.*?<span class="hash"[^>]*>SHA256: ([a-fA-F0-9]{64})</span>`)
		seen := map[string]bool{}
		for _, m := range re.FindAllStringSubmatch(prox, -1) {
			n := m[1]
			product := ""
			label := ""
			if strings.HasPrefix(n, "proxmox-ve_") {
				product = "pve"
				label = "Proxmox VE"
			} else if strings.HasPrefix(n, "proxmox-backup-server_") {
				product = "pbs"
				label = "Proxmox Backup Server"
			} else {
				continue
			}
			a := "amd64"
			if strings.Contains(n, "arm64") {
				a = "arm64"
			}
			id := product + "-" + a
			if seen[id] {
				continue
			}
			seen[id] = true
			s.add(Release{ID: releaseID(product, strings.TrimSuffix(strings.SplitN(n, "_", 2)[1], ".iso"), a), Name: label, OS: product, Arch: a, Version: strings.TrimSuffix(strings.SplitN(n, "_", 2)[1], ".iso"), URL: "https://enterprise.proxmox.com/iso/" + n, SHA256: strings.ToLower(m[2])})
		}
	}
}

func (s *source) raspios() {
	// Raspberry Pi OS publishes compressed disk images rather than ISOs.
	piIndex, e := fetchText(s.ctx, "https://downloads.raspberrypi.com/raspios_lite_arm64/images/")
	if e != nil {
		s.warn("Raspberry Pi OS: " + e.Error())
	} else {
		dirs := regexp.MustCompile(`href="(raspios_lite_arm64-[0-9]{4}-[0-9]{2}-[0-9]{2})/"`).FindAllStringSubmatch(piIndex, -1)
		sort.Slice(dirs, func(i, j int) bool { return dirs[i][1] > dirs[j][1] })
		if len(dirs) > 0 {
			dir := "https://downloads.raspberrypi.com/raspios_lite_arm64/images/" + dirs[0][1] + "/"
			page, e := fetchText(s.ctx, dir)
			if e == nil {
				name := regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}-raspios-[a-z]+-arm64-lite\.img\.xz`).FindString(page)
				if name != "" {
					sum, e := fetchText(s.ctx, dir+name+".sha256")
					if e == nil {
						hash := regexp.MustCompile(`(?i)[a-f0-9]{64}`).FindString(sum)
						version := name[:10]
						s.add(Release{ID: releaseID("raspios", version, "arm64"), Name: "Raspberry Pi OS Lite", OS: "raspios", Arch: "arm64", Version: version, URL: dir + name, SHA256: strings.ToLower(hash), Format: "raw-xz"})
					} else {
						s.warn("Raspberry Pi OS: " + e.Error())
					}
				}
			} else {
				s.warn("Raspberry Pi OS: " + e.Error())
			}
		}
	}
}

func download(ctx context.Context, url, dest, expected string, progress func(int64)) error {
	return downloadWithSize(ctx, url, dest, expected, func(int64) {}, progress)
}

// Request url from the given offset. The client's redirect rules still apply.
func requestFrom(ctx context.Context, url string, offset int64) (*http.Response, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return nil, e
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	return httpClient.Do(req)
}

// Return the first byte and full size announced by a 206 response.
// The size is -1 when the server does not know it.
func contentRange(res *http.Response) (start, size int64, ok bool) {
	m := regexp.MustCompile(`^bytes ([0-9]+)-[0-9]+/([0-9]+|\*)$`).FindStringSubmatch(res.Header.Get("Content-Range"))
	if m == nil {
		return 0, 0, false
	}
	start, e := strconv.ParseInt(m[1], 10, 64)
	if e != nil {
		return 0, 0, false
	}
	if m[2] == "*" {
		return start, -1, true
	}
	size, e = strconv.ParseInt(m[2], 10, 64)
	return start, size, e == nil
}

// An interrupted transfer keeps its .part file, and the next call resumes it.
// The digest always covers the whole file, so a part that no longer matches
// upstream fails verification and is deleted. Without a digest there is nothing
// to check an old part against, so those downloads always start over.
func downloadWithSize(ctx context.Context, url, dest, expected string, size, progress func(int64)) error {
	part, expected := dest+".part", strings.ToLower(expected)
	// Never write through a link left in place of the part file.
	if st, e := os.Lstat(part); e == nil && !st.Mode().IsRegular() {
		if e = os.Remove(part); e != nil {
			return e
		}
	}
	flags := os.O_CREATE | os.O_RDWR
	if expected == "" {
		flags |= os.O_TRUNC
	}
	f, e := os.OpenFile(part, flags, 0600)
	if e != nil {
		return e
	}
	keep := false
	defer func() {
		f.Close()
		if !keep {
			os.Remove(part)
		}
	}()
	h := sha256.New()
	total, e := io.Copy(h, f)
	if e != nil {
		return e
	}
	finish := func() error {
		if e := f.Close(); e != nil {
			return e
		}
		return os.Rename(part, dest)
	}
	if total > 0 && hex.EncodeToString(h.Sum(nil)) == expected {
		return finish()
	}
	interrupted := func(e error) error {
		keep = expected != "" && total > 0
		return e
	}
	restart := func() error {
		h.Reset()
		total = 0
		if e := f.Truncate(0); e != nil {
			return e
		}
		_, e := f.Seek(0, io.SeekStart)
		return e
	}

	res, e := requestFrom(ctx, url, total)
	if e != nil {
		return interrupted(e)
	}
	defer func() { res.Body.Close() }()
	want := res.ContentLength
	if total > 0 {
		start, full, ok := contentRange(res)
		switch {
		case res.StatusCode == http.StatusPartialContent && ok && start == total:
			want = full
		case res.StatusCode == http.StatusOK:
			// The server ignored the range and sends the whole file.
			if e = restart(); e != nil {
				return e
			}
		case res.StatusCode == http.StatusPartialContent || res.StatusCode == http.StatusRequestedRangeNotSatisfiable:
			// The part does not fit the upstream file. Ask for all of it.
			if e = restart(); e != nil {
				return e
			}
			res.Body.Close()
			again, e := requestFrom(ctx, url, 0)
			if e != nil {
				return e
			}
			res, want = again, again.ContentLength
		}
	}
	// Only a resumed transfer still has bytes on disk here.
	if res.StatusCode != http.StatusOK && (res.StatusCode != http.StatusPartialContent || total == 0) {
		return interrupted(fmt.Errorf("HTTP %d", res.StatusCode))
	}
	// A resumed transfer only needs room for the missing bytes.
	if e = requireSpace(filepath.Dir(dest), want-total); e != nil {
		return interrupted(e)
	}
	size(want)
	buf := make([]byte, 1024*1024)
	last := total
	for {
		n, er := res.Body.Read(buf)
		if n > 0 {
			if _, e = f.Write(buf[:n]); e != nil {
				return e
			}
			h.Write(buf[:n])
			total += int64(n)
			if total-last >= 64<<20 {
				progress(total)
				last = total
			}
		}
		if er == io.EOF {
			break
		}
		if er != nil {
			return interrupted(er)
		}
	}
	// A server may answer with less than the requested range.
	if total < want {
		return interrupted(io.ErrUnexpectedEOF)
	}
	if expected != "" && hex.EncodeToString(h.Sum(nil)) != expected {
		return fmt.Errorf("SHA256 incorrect")
	}
	return finish()
}

// Delete parts of downloads nobody resumed for a week. Only safe at startup,
// before any transfer runs.
// List the directories instead of using a glob, whose patterns would also
// match characters of the data directory's own path. Links are never followed.
func removeStaleParts(dir string) {
	for _, sub := range []string{dir, filepath.Join(dir, "boot")} {
		if st, e := os.Lstat(sub); e != nil || !st.IsDir() {
			continue
		}
		entries, _ := os.ReadDir(sub)
		for _, entry := range entries {
			if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".part") {
				continue
			}
			if info, e := entry.Info(); e == nil && time.Since(info.ModTime()) > 7*24*time.Hour {
				os.Remove(filepath.Join(sub, entry.Name()))
			}
		}
	}
}
func writeJSON(path string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	tmp := path + ".tmp"
	if e = os.WriteFile(tmp, b, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, path)
}
func mediaDir(root, id string) string { return filepath.Join(root, "media", id) }
