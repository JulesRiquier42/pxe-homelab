package server

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

// fakeMirrors answers each URL from pages. Other URLs return 404.
func fakeMirrors(t *testing.T, pages map[string]string, before func(url string)) {
	t.Helper()
	original := httpClient
	t.Cleanup(func() { httpClient = original })
	httpClient = &http.Client{Transport: metadataTransport(func(r *http.Request) (*http.Response, error) {
		url := r.URL.String()
		before(url)
		body, ok := pages[url]
		status := 200
		if !ok {
			status = 404
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
}

func TestLatestCatalogPrefersUbuntuLTS(t *testing.T) {
	sum := func(digit string) string { return strings.Repeat(digit, 64) }
	pages := map[string]string{
		"https://releases.ubuntu.com/": `<a href="24.04/"><a href="25.04/"><a href="26.04/"><a href="26.10/"><a href="27.04/">`,
		"https://releases.ubuntu.com/26.04/SHA256SUMS": sum("1") + " *ubuntu-26.04-live-server-amd64.iso\n" +
			sum("2") + " *ubuntu-26.04.10-live-server-amd64.iso\n" + sum("3") + " *ubuntu-26.04.9-live-server-amd64.iso\n",
		"https://cdimage.ubuntu.com/releases/26.04/release/SHA256SUMS": sum("4") + " *ubuntu-26.04-live-server-arm64.iso\n" +
			sum("5") + " *ubuntu-26.04.1-live-server-arm64.iso\n" +
			sum("6") + " *ubuntu-26.04-preinstalled-server-arm64+raspi.img.xz\n" +
			sum("7") + " *ubuntu-26.04.1-preinstalled-server-arm64+raspi.img.xz\n",
		"https://geo.mirror.pkgbuild.com/iso/latest/sha256sums.txt": sum("8") + "  archlinux-2026.01.01-x86_64.iso\n",
	}
	var previous []string
	// Answer sources in opposite orders. Neither results nor warnings may move.
	for _, slow := range []string{"ubuntu.com", "pkgbuild.com"} {
		fakeMirrors(t, pages, func(url string) {
			if strings.Contains(url, slow) {
				time.Sleep(20 * time.Millisecond)
			}
		})
		releases, warnings := latestCatalog(context.Background())
		var got []string
		for _, r := range releases {
			got = append(got, r.ID+" "+r.SHA256[:1])
		}
		want := []string{"arch-2026-01-01-amd64 8", "ubuntu-pi-26-04-1-arm64 7", "ubuntu-26-04-10-amd64 2", "ubuntu-26-04-1-arm64 5"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		// Debian twice, Rocky, Proxmox and Raspberry Pi OS are unreachable here.
		if len(warnings) != 5 || !strings.HasPrefix(warnings[0], "Debian amd64") || !strings.HasPrefix(warnings[4], "Raspberry Pi OS") {
			t.Fatalf("unexpected warnings: %v", warnings)
		}
		if previous != nil && !reflect.DeepEqual(previous, warnings) {
			t.Fatalf("warning order changed: %v then %v", previous, warnings)
		}
		previous = warnings
	}
}

func TestLatestCatalogRunsSourcesConcurrently(t *testing.T) {
	// Each index waits for the others, so a sequential refresh times out.
	indexes := map[string]bool{
		"https://releases.ubuntu.com/":                                         true,
		"https://geo.mirror.pkgbuild.com/iso/latest/sha256sums.txt":            true,
		"https://download.rockylinux.org/pub/rocky/":                           true,
		"https://enterprise.proxmox.com/iso/":                                  true,
		"https://downloads.raspberrypi.com/raspios_lite_arm64/images/":         true,
		"https://cdimage.debian.org/debian-cd/current/amd64/iso-cd/SHA256SUMS": true,
		"https://cdimage.debian.org/debian-cd/current/arm64/iso-cd/SHA256SUMS": true,
	}
	arrived := make(chan struct{}, len(indexes))
	release := make(chan struct{})
	fakeMirrors(t, nil, func(url string) {
		if indexes[url] {
			arrived <- struct{}{}
			<-release
		}
	})
	done := make(chan struct{})
	go func() { defer close(done); latestCatalog(context.Background()) }()
	timeout := time.After(10 * time.Second)
	missing := 0
	for range indexes {
		select {
		case <-arrived:
		case <-timeout:
			missing++
		}
		if missing > 0 {
			break
		}
	}
	close(release)
	<-done
	if missing > 0 {
		t.Fatal("sources are still queried one after the other")
	}
}
