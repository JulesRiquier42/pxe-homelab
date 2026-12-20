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
	"strings"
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
func versionsForPi(index string) []string {
	matches := regexp.MustCompile(`href="([0-9]{2}\.[0-9]{2})/"`).FindAllStringSubmatch(index, -1)
	out := []string{}
	for _, m := range matches {
		out = append(out, m[1])
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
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
func latestCatalog(ctx context.Context) ([]Release, []string) {
	var out []Release
	var errs []string
	add := func(r Release) {
		if r.SHA256 != "" {
			out = append(out, r)
		} else {
			errs = append(errs, r.Name+" "+r.Arch+": checksum absent")
		}
	}
	for _, a := range []string{"amd64", "arm64"} {
		// Debian's current ISO and netboot artifacts share the stable suite.
		dir := "https://cdimage.debian.org/debian-cd/current/" + a + "/iso-cd/"
		sums, e := fetchText(ctx, dir+"SHA256SUMS")
		if e != nil {
			errs = append(errs, "Debian "+a+": "+e.Error())
			continue
		}
		name := regexp.MustCompile(`debian-[0-9.]+-` + a + `-netinst\.iso`).FindString(sums)
		if name == "" {
			errs = append(errs, "Debian "+a+": ISO introuvable")
			continue
		}
		netbase := "https://deb.debian.org/debian/dists/stable/main/installer-" + a + "/current/images/netboot/debian-installer/" + a + "/"
		netSums, e := fetchText(ctx, "https://deb.debian.org/debian/dists/stable/main/installer-"+a+"/current/images/SHA256SUMS")
		if e != nil {
			errs = append(errs, "Debian netboot "+a+": "+e.Error())
			continue
		}
		kernelSHA := checksumFor(netSums, "./netboot/debian-installer/"+a+"/linux")
		initrdSHA := checksumFor(netSums, "./netboot/debian-installer/"+a+"/initrd.gz")
		if kernelSHA == "" || initrdSHA == "" {
			errs = append(errs, "Debian netboot "+a+": sommes absentes")
			continue
		}

		add(Release{ID: releaseID("debian", strings.TrimSuffix(strings.TrimPrefix(name, "debian-"), "-"+a+"-netinst.iso"), a), Name: "Debian", OS: "debian", Arch: a, Version: strings.TrimSuffix(strings.TrimPrefix(name, "debian-"), "-"+a+"-netinst.iso"), URL: dir + name, SHA256: checksumFor(sums, name), KernelURL: netbase + "linux", InitrdURL: netbase + "initrd.gz", KernelSHA: kernelSHA, InitrdSHA: initrdSHA})
	}
	index, e := fetchText(ctx, "https://releases.ubuntu.com/")
	if e != nil {
		errs = append(errs, "Ubuntu: "+e.Error())
	} else {
		versions := regexp.MustCompile(`href="([0-9]{2}\.[0-9]{2})/"`).FindAllStringSubmatch(index, -1)
		sort.Slice(versions, func(i, j int) bool { return versions[i][1] > versions[j][1] })
		if len(versions) > 0 {
			v := versions[0][1]
			for _, a := range []string{"amd64", "arm64"} {
				dir := "https://releases.ubuntu.com/" + v + "/"
				if a == "arm64" {
					dir = "https://cdimage.ubuntu.com/releases/" + v + "/release/"
				}
				sums, e := fetchText(ctx, dir+"SHA256SUMS")
				if e != nil {
					errs = append(errs, "Ubuntu "+a+": "+e.Error())
					continue
				}
				name := regexp.MustCompile(`ubuntu-[0-9.]+-live-server-` + a + `\.iso`).FindString(sums)
				if name == "" {
					errs = append(errs, "Ubuntu "+a+": ISO introuvable")
					continue
				}
				add(Release{ID: releaseID("ubuntu", strings.TrimSuffix(strings.TrimPrefix(name, "ubuntu-"), "-live-server-"+a+".iso"), a), Name: "Ubuntu Server", OS: "ubuntu", Arch: a, Version: strings.TrimSuffix(strings.TrimPrefix(name, "ubuntu-"), "-live-server-"+a+".iso"), URL: dir + name, SHA256: checksumFor(sums, name)})
			}
		}
	}
	archDir := "https://geo.mirror.pkgbuild.com/iso/latest/"
	sums, e := fetchText(ctx, archDir+"sha256sums.txt")
	if e != nil {
		errs = append(errs, "Arch: "+e.Error())
	} else {
		n := regexp.MustCompile(`archlinux-[0-9.]+-x86_64\.iso`).FindString(sums)
		if n != "" {
			add(Release{ID: releaseID("arch", strings.TrimSuffix(strings.TrimPrefix(n, "archlinux-"), "-x86_64.iso"), "amd64"), Name: "Arch Linux", OS: "arch", Arch: "amd64", Version: strings.TrimSuffix(strings.TrimPrefix(n, "archlinux-"), "-x86_64.iso"), URL: archDir + n, SHA256: checksumFor(sums, n)})
		} else {
			errs = append(errs, "Arch: ISO introuvable")
		}
	}
	rocky, e := fetchText(ctx, "https://download.rockylinux.org/pub/rocky/")
	if e != nil {
		errs = append(errs, "Rocky: "+e.Error())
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
			for _, pair := range [][2]string{{"amd64", "x86_64"}, {"arm64", "aarch64"}} {
				dir := "https://download.rockylinux.org/pub/rocky/" + v + "/isos/" + pair[1] + "/"
				page, e := fetchText(ctx, dir)
				if e != nil {
					errs = append(errs, "Rocky "+pair[0]+": "+e.Error())
					continue
				}
				n := regexp.MustCompile(`Rocky-` + v + `-latest-` + pair[1] + `-boot\.iso`).FindString(page)
				if n == "" {
					errs = append(errs, "Rocky "+pair[0]+": ISO introuvable")
					continue
				}
				sum, e := fetchText(ctx, dir+n+".CHECKSUM")
				if e != nil {
					errs = append(errs, "Rocky: "+e.Error())
					continue
				}
				add(Release{ID: releaseID("rocky", v, pair[0]), Name: "Rocky Linux", OS: "rocky", Arch: pair[0], Version: v, URL: dir + n, SHA256: checksumFor(sum, n), Repo: "https://download.rockylinux.org/pub/rocky/" + v + "/BaseOS/" + pair[1] + "/os/"})
			}
		}
	}
	prox, e := fetchText(ctx, "https://enterprise.proxmox.com/iso/")
	if e != nil {
		errs = append(errs, "Proxmox: "+e.Error())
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
			add(Release{ID: releaseID(product, strings.TrimSuffix(strings.SplitN(n, "_", 2)[1], ".iso"), a), Name: label, OS: product, Arch: a, Version: strings.TrimSuffix(strings.SplitN(n, "_", 2)[1], ".iso"), URL: "https://enterprise.proxmox.com/iso/" + n, SHA256: strings.ToLower(m[2])})
		}
	}

	// Raspberry Pi OS publishes compressed disk images rather than ISOs.
	piIndex, e := fetchText(ctx, "https://downloads.raspberrypi.com/raspios_lite_arm64/images/")
	if e != nil {
		errs = append(errs, "Raspberry Pi OS: "+e.Error())
	} else {
		dirs := regexp.MustCompile(`href="(raspios_lite_arm64-[0-9]{4}-[0-9]{2}-[0-9]{2})/"`).FindAllStringSubmatch(piIndex, -1)
		sort.Slice(dirs, func(i, j int) bool { return dirs[i][1] > dirs[j][1] })
		if len(dirs) > 0 {
			dir := "https://downloads.raspberrypi.com/raspios_lite_arm64/images/" + dirs[0][1] + "/"
			page, e := fetchText(ctx, dir)
			if e == nil {
				name := regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}-raspios-[a-z]+-arm64-lite\.img\.xz`).FindString(page)
				if name != "" {
					sum, e := fetchText(ctx, dir+name+".sha256")
					if e == nil {
						hash := regexp.MustCompile(`(?i)[a-f0-9]{64}`).FindString(sum)
						version := name[:10]
						add(Release{ID: releaseID("raspios", version, "arm64"), Name: "Raspberry Pi OS Lite", OS: "raspios", Arch: "arm64", Version: version, URL: dir + name, SHA256: strings.ToLower(hash), Format: "raw-xz"})
					} else {
						errs = append(errs, "Raspberry Pi OS: "+e.Error())
					}
				}
			} else {
				errs = append(errs, "Raspberry Pi OS: "+e.Error())
			}
		}
	}
	if len(versionsForPi(index)) > 0 {
		v := versionsForPi(index)[0]
		dir := "https://cdimage.ubuntu.com/releases/" + v + "/release/"
		sums, e := fetchText(ctx, dir+"SHA256SUMS")
		if e == nil {
			name := regexp.MustCompile(`ubuntu-[0-9.]+-preinstalled-server-arm64\+raspi\.img\.xz`).FindString(sums)
			if name != "" {
				version := strings.TrimSuffix(strings.TrimPrefix(name, "ubuntu-"), "-preinstalled-server-arm64+raspi.img.xz")
				add(Release{ID: releaseID("ubuntu-pi", version, "arm64"), Name: "Ubuntu Server pour Pi", OS: "ubuntu-pi", Arch: "arm64", Version: version, URL: dir + name, SHA256: checksumFor(sums, name), Format: "raw-xz"})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name+out[i].Arch < out[j].Name+out[j].Arch })
	return out, errs
}

func download(ctx context.Context, url, dest, expected string, progress func(int64)) error {
	return downloadWithSize(ctx, url, dest, expected, func(int64) {}, progress)
}
func downloadWithSize(ctx context.Context, url, dest, expected string, size, progress func(int64)) error {
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return e
	}
	res, e := httpClient.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	size(res.ContentLength)
	f, e := os.OpenFile(dest+".part", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer os.Remove(dest + ".part")
	h := sha256.New()
	buf := make([]byte, 1024*1024)
	var total, last int64
	for {
		n, er := res.Body.Read(buf)
		if n > 0 {
			if _, e = f.Write(buf[:n]); e != nil {
				f.Close()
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
			f.Close()
			return er
		}
	}
	if e = f.Close(); e != nil {
		return e
	}
	if expected != "" && hex.EncodeToString(h.Sum(nil)) != strings.ToLower(expected) {
		return fmt.Errorf("SHA256 incorrect")
	}
	return os.Rename(dest+".part", dest)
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
