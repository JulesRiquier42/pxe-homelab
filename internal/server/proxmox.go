package server

import (
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
)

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
	extract := func(source, dest string) error {
		f, e := os.Create(dest)
		if e != nil {
			return e
		}
		cmd := exec.CommandContext(ctx, "bsdtar", "-xOf", image, source)
		cmd.Stdout = f
		e = cmd.Run()
		ce := f.Close()
		if e != nil {
			return fmt.Errorf("extraction %s : %w", source, e)
		}
		return ce
	}
	if e = extract("boot/linux26", filepath.Join(out, "vmlinuz")); e != nil {
		return e
	}
	compressed := filepath.Join(tmp, "initrd.zst")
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
	dest, e := os.Create(filepath.Join(out, "initrd.img"))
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
	target := filepath.Join(out, "proxmox.iso")
	src, e := os.Open(image)
	if e != nil {
		return e
	}
	defer src.Close()
	info, e := src.Stat()
	if e != nil {
		return e
	}
	if e = requireSpace(out, info.Size()); e != nil {
		return e
	}
	dst, e := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = io.Copy(dst, src)
	ce = dst.Close()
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
