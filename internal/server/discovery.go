package server

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Discovery is opt-in. Only publisher metadata is requested, and neither a
// search term nor a URL from the client is ever sent to an upstream server.
type discovery struct {
	ctx      context.Context
	mu       sync.Mutex
	found    map[string]Release
	warnings map[string]bool
}

func (d *discovery) text(source, url string) string {
	body, err := fetchText(d.ctx, url)
	if err != nil {
		d.warn(source)
		return ""
	}
	return body
}

func (d *discovery) warn(source string) {
	d.mu.Lock()
	d.warnings[source] = true
	d.mu.Unlock()
}

var sha256RE = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (d *discovery) add(r Release) {
	if r.ID == "" {
		r.ID = releaseID(r.OS, r.Version, r.Arch)
	}
	if !idRE.MatchString(r.ID) || !sha256RE.MatchString(r.SHA256) || !strings.HasPrefix(r.URL, "https://") {
		d.warn(r.Name)
		return
	}
	d.mu.Lock()
	d.found[r.ID] = r
	d.mu.Unlock()
}

func recent(index, pattern string, limit int) []string {
	var values []string
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(index, -1) {
		if !seen[m[1]] {
			values = append(values, m[1])
			seen[m[1]] = true
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(values)))
	if len(values) > limit {
		values = values[:limit]
	}
	return values
}

func (d *discovery) ubuntu(arch string) {
	index := d.text("Ubuntu", "https://releases.ubuntu.com/")
	// Latest advertised release plus two recent LTS series.
	count := 0
	for i, v := range recent(index, `href="([0-9]{2}\.[0-9]{2})/"`, 16) {
		if v < "22.04" || count == 3 {
			break
		}
		if i != 0 && (!strings.HasSuffix(v, ".04") || (v[1]-'0')%2 != 0) {
			continue
		}
		count++
		dir := "https://releases.ubuntu.com/" + v + "/"
		if arch == "arm64" {
			dir = "https://cdimage.ubuntu.com/releases/" + v + "/release/"
		}
		sums := d.text("Ubuntu", dir+"SHA256SUMS")
		for _, m := range regexp.MustCompile(`(?m)^([a-fA-F0-9]{64})\s+\*?(ubuntu-([0-9.]+)-(desktop-|live-server-|preinstalled-server-)`+arch+`(\.iso|\+raspi\.img\.xz))\s*$`).FindAllStringSubmatch(sums, -1) {
			r := Release{Version: m[3], Arch: arch, URL: dir + m[2], SHA256: strings.ToLower(m[1])}
			switch {
			case m[4] == "live-server-" && m[5] == ".iso":
				r.OS, r.Name = "ubuntu", "Ubuntu Server"
			case m[4] == "desktop-" && m[5] == ".iso" && v >= "24.04":
				r.OS, r.Name = "ubuntu-desktop", "Ubuntu Desktop"
			case m[4] == "preinstalled-server-" && m[5] == "+raspi.img.xz" && arch == "arm64" && v >= "24.04":
				r.OS, r.Name, r.Format = "ubuntu-pi", "Ubuntu Server pour Pi", "raw-xz"
			default:
				continue
			}
			d.add(r)
		}
	}
	if count == 0 {
		d.warn("Ubuntu")
	}
}

func (d *discovery) centos(arch, machine string) {
	for _, v := range []string{"10", "9"} {
		base := "https://mirror.stream.centos.org/" + v + "-stream/BaseOS/" + machine + "/"
		dir := base + "iso/"
		index := d.text("CentOS Stream", dir)
		builds := recent(index, `href="CentOS-Stream-`+v+`-([0-9]{8}\.[0-9]+)-`+machine+`-boot\.iso"`, 1)
		if len(builds) == 0 {
			d.warn("CentOS Stream")
			continue
		}
		n := "CentOS-Stream-" + v + "-" + builds[0] + "-" + machine + "-boot.iso"
		sums := d.text("CentOS Stream", dir+n+".SHA256SUM")
		d.add(Release{OS: "centos", Name: "CentOS Stream", Arch: arch, Version: v + "-" + builds[0], URL: dir + n, SHA256: checksumFor(sums, n), Repo: base + "os/"})
	}
}

func (d *discovery) rocky(arch, machine string) {
	for _, v := range []string{"10", "9"} {
		base := "https://download.rockylinux.org/pub/rocky/" + v + "/"
		dir := base + "isos/" + machine + "/"
		n := "Rocky-" + v + "-latest-" + machine + "-boot.iso"
		sums := d.text("Rocky Linux", dir+n+".CHECKSUM")
		d.add(Release{OS: "rocky", Name: "Rocky Linux", Arch: arch, Version: v, URL: dir + n, SHA256: checksumFor(sums, n), Repo: base + "BaseOS/" + machine + "/os/"})
	}
}

func (d *discovery) arch() {
	const base = "https://geo.mirror.pkgbuild.com/iso/"
	versions := recent(d.text("Arch Linux", base), `href="([0-9]{4}\.[0-9]{2}\.[0-9]{2})/"`, 3)
	if len(versions) == 0 {
		d.warn("Arch Linux")
	}
	for _, v := range versions {
		dir := base + v + "/"
		n := "archlinux-" + v + "-x86_64.iso"
		sums := d.text("Arch Linux", dir+"sha256sums.txt")
		d.add(Release{OS: "arch", Name: "Arch Linux", Arch: "amd64", Version: v, URL: dir + n, SHA256: checksumFor(sums, n)})
	}
}

func (d *discovery) pi(desktop bool) {
	product, suffix, family, label := "raspios_lite_arm64", "-lite", "raspios", "Raspberry Pi OS Lite"
	if desktop {
		product, suffix, family, label = "raspios_arm64", "", "raspios-desktop", "Raspberry Pi OS Desktop"
	}
	base := "https://downloads.raspberrypi.com/" + product + "/images/"
	dates := recent(d.text(label, base), `href="(`+product+`-[0-9]{4}-[0-9]{2}-[0-9]{2})/"`, 3)
	if len(dates) == 0 {
		d.warn(label)
	}
	for _, date := range dates {
		dir := base + date + "/"
		n := regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}-raspios-[a-z]+-arm64` + suffix + `\.img\.xz`).FindString(d.text(label, dir))
		if n == "" {
			d.warn(label)
			continue
		}
		sums := d.text(label, dir+n+".sha256")
		d.add(Release{OS: family, Name: label, Arch: "arm64", Version: n[:10], Format: "raw-xz", URL: dir + n, SHA256: checksumFor(sums, n)})
	}
}

func (d *discovery) proxmox() {
	const base = "https://enterprise.proxmox.com/iso/"
	page := d.text("Proxmox", base)
	re := regexp.MustCompile(`(?s)<span class="filename">(proxmox-(ve|backup-server)_([0-9]+)\.([0-9]+)-([0-9]+)(-arm64)?\.iso)</span>.*?<span class="hash"[^>]*>SHA256: ([a-fA-F0-9]{64})</span>`)
	matches := re.FindAllStringSubmatch(page, -1)
	if len(matches) == 0 {
		d.warn("Proxmox")
	}
	for _, m := range matches {
		family, label, arch, minMajor := "pve", "Proxmox VE", "amd64", 8
		if m[2] == "backup-server" {
			family, label, minMajor = "pbs", "Proxmox Backup Server", 3
		}
		if m[6] != "" {
			arch = "arm64"
		}
		var major, minor int
		fmt.Sscan(m[3], &major)
		fmt.Sscan(m[4], &minor)
		if major < minMajor || (major == minMajor && minor < 2) {
			continue
		}
		d.add(Release{OS: family, Name: label, Version: m[3] + "." + m[4] + "-" + m[5] + m[6], Arch: arch, URL: base + m[1], SHA256: strings.ToLower(m[7])})
	}
}

func extendedCatalog(ctx context.Context) (map[string]Release, []string) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	d := &discovery{ctx: ctx, found: map[string]Release{}, warnings: map[string]bool{}}
	var wg sync.WaitGroup
	start := func(f func()) { wg.Add(1); go func() { defer wg.Done(); f() }() }
	start(d.arch)
	start(d.proxmox)
	start(func() { d.pi(false) })
	start(func() { d.pi(true) })
	for arch, machine := range map[string]string{"amd64": "x86_64", "arm64": "aarch64"} {
		start(func() { d.ubuntu(arch) })
		start(func() { d.centos(arch, machine) })
		start(func() { d.rocky(arch, machine) })
	}
	wg.Wait()
	var warnings []string
	for name := range d.warnings {
		warnings = append(warnings, name)
	}
	sort.Strings(warnings)
	return d.found, warnings
}

// Serialize concurrent extended lookups and keep them separate from the
// normal catalog. An approved download will enter the shared local cache.
func (a *App) discover() []string {
	a.discoveryMu.Lock()
	defer a.discoveryMu.Unlock()
	if time.Now().Before(a.discoveryUntil) {
		return a.discoveryWarnings
	}
	found, warnings := extendedCatalog(a.ctx)
	a.mu.Lock()
	if len(warnings) == 0 {
		a.extra = map[string]Release{}
	}
	if a.extra == nil {
		a.extra = map[string]Release{}
	}
	for _, r := range found {
		if cached, ok := a.local[r.ID]; ok && cached.SHA256 != r.SHA256 {
			r.ID += "-" + r.SHA256[:12]
			r.Version += " [" + r.SHA256[:12] + "]"
		}
		a.extra[r.ID] = r
	}
	a.mu.Unlock()
	a.discoveryWarnings = warnings
	ttl := 10 * time.Minute
	if len(warnings) > 0 {
		ttl = time.Minute
	}
	a.discoveryUntil = time.Now().Add(ttl)
	return warnings
}
