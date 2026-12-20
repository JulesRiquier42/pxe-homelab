package server

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

const proxmoxBootPrefix = ".proxmox-boot-"

var proxmoxBootFiles = []string{"vmlinuz", "initrd.img"}

// One lock per media directory. Jobs for different releases do not wait for each other.
var proxmoxBootLocks sync.Map

// The kernel and initrd only depend on the ISO, so they are prepared once next
// to it. The dotted directory name keeps them out of /media.
func linkProxmoxBoot(ctx context.Context, image, out string) error {
	media := filepath.Dir(image)
	lock, _ := proxmoxBootLocks.LoadOrStore(media, new(sync.Mutex))
	lock.(*sync.Mutex).Lock()
	defer lock.(*sync.Mutex).Unlock()
	// Name the files after the ISO's content. Size and date can survive a
	// replacement, so only the digest proves the cached files still match.
	sum, e := fileSHA256(ctx, image)
	if e != nil {
		return e
	}
	cache := filepath.Join(media, proxmoxBootPrefix+sum)
	if _, e = os.Stat(cache); os.IsNotExist(e) {
		e = buildProxmoxBoot(ctx, image, media, cache)
	}
	if e != nil {
		return e
	}
	for _, name := range proxmoxBootFiles {
		if e = linkOrCopy(filepath.Join(cache, name), filepath.Join(out, name)); e != nil {
			return e
		}
	}
	return nil
}

// The final rename publishes both files at once. Anything else with the prefix
// is an interrupted build or belongs to a replaced ISO.
func buildProxmoxBoot(ctx context.Context, image, media, cache string) error {
	entries, e := os.ReadDir(media)
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), proxmoxBootPrefix) {
			if e = os.RemoveAll(filepath.Join(media, entry.Name())); e != nil {
				return e
			}
		}
	}
	tmp, e := os.MkdirTemp(media, proxmoxBootPrefix+"tmp-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	if e = extractProxmoxBoot(ctx, image, tmp); e != nil {
		return e
	}
	return os.Rename(tmp, cache)
}

func fileSHA256(ctx context.Context, path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if e = ctx.Err(); e != nil {
			return "", e
		}
		n, e := f.Read(buf)
		h.Write(buf[:n])
		if e == io.EOF {
			return hex.EncodeToString(h.Sum(nil)), nil
		}
		if e != nil {
			return "", e
		}
	}
}

// A hard link costs no space and survives the deletion of the cached image.
func linkOrCopy(source, dest string) error {
	if os.Link(source, dest) == nil {
		return nil
	}
	src, e := os.Open(source)
	if e != nil {
		return e
	}
	defer src.Close()
	// Never truncate an existing file, it could be a link to the cache.
	dst, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = io.Copy(dst, src)
	if ce := dst.Close(); e == nil {
		e = ce
	}
	return e
}

func extractProxmoxBoot(ctx context.Context, image, dir string) error {
	extract := func(source, dest string) error {
		f, e := os.Create(dest)
		if e != nil {
			return e
		}
		cmd := exec.CommandContext(ctx, "bsdtar", "-xOf", image, source)
		cmd.Stdout = f
		if e = cmd.Run(); e == nil {
			e = f.Sync()
		}
		ce := f.Close()
		if e != nil {
			return fmt.Errorf("extraction %s : %w", source, e)
		}
		return ce
	}
	e := extract("boot/linux26", filepath.Join(dir, "vmlinuz"))
	if e != nil {
		return e
	}
	compressed := filepath.Join(dir, "initrd.zst")
	if e = extract("boot/initrd.img", compressed); e != nil {
		return e
	}
	in, e := os.Open(compressed)
	if e != nil {
		return e
	}
	magic := make([]byte, 4)
	_, e = io.ReadFull(in, magic)
	in.Close()
	if e != nil {
		return e
	}
	dest, e := os.Create(filepath.Join(dir, "initrd.img"))
	if e != nil {
		return e
	}
	gz := gzip.NewWriter(dest)
	if magic[0] == 0x28 && magic[1] == 0xb5 && magic[2] == 0x2f && magic[3] == 0xfd {
		cmd := exec.CommandContext(ctx, "zstd", "-dc", compressed)
		cmd.Stdout = gz
		e = cmd.Run()
	} else if magic[0] == 0x1f && magic[1] == 0x8b {
		var f *os.File
		f, e = os.Open(compressed)
		if e == nil {
			defer f.Close()
			var z *gzip.Reader
			z, e = gzip.NewReader(f)
			if e == nil {
				_, e = io.Copy(gz, z)
				z.Close()
			}
		}
	} else {
		e = fmt.Errorf("compression initrd inconnue")
	}
	ce := gz.Close()
	if ce == nil {
		ce = dest.Sync()
	}
	de := dest.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if de != nil {
		return de
	}
	return os.Remove(compressed)
}

// Prepare the same PXE components used by the Proxmox installer assistant.
// The original ISO remains untouched. The copied ISO carries only the answer URL.
func prepareProxmoxNative(ctx context.Context, image, out, answerURL string) error {
	if e := os.MkdirAll(out, 0700); e != nil {
		return e
	}
	tmp, e := os.MkdirTemp(out, ".work-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	run := func(name string, args ...string) ([]byte, error) {
		b, e := exec.CommandContext(ctx, name, args...).Output()
		if e != nil {
			return nil, fmt.Errorf("%s a échoué : %w", name, e)
		}
		return b, nil
	}
	report, e := run("xorriso", "-dev", image, "-report_system_area", "cmd")
	if e != nil {
		return e
	}
	m := regexp.MustCompile(`-volume_date uuid '([0-9]+)'`).FindSubmatch(report)
	if len(m) != 2 {
		return fmt.Errorf("UUID de volume Proxmox introuvable")
	}
	uuid := string(m[1])
	if e = linkProxmoxBoot(ctx, image, out); e != nil {
		return e
	}
	target := filepath.Join(out, "proxmox.iso")
	src, e := os.Open(image)
	if e != nil {
		return e
	}
	defer src.Close()
	dst, e := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = io.Copy(dst, src)
	ce := dst.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	mode := filepath.Join(tmp, "mode.toml")
	// URLs are validated as an origin and a random hex token before reaching here.
	contents := "mode = \"http\"\npartition_label = \"proxmox-ais\"\n[http]\nurl = " + quote(answerURL) + "\n"
	if e = os.WriteFile(mode, []byte(contents), 0600); e != nil {
		return e
	}
	_, e = run("xorriso", "-boot_image", "any", "keep", "-volume_date", "uuid", uuid, "-dev", target, "-map", mode, "/auto-installer-mode.toml")
	if e != nil {
		return e
	}
	return nil
}
