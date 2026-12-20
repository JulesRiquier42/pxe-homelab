#!/usr/bin/env bash
# Source this file from the installer or run it to update an existing server.
set -euo pipefail

stage_graphical() {
  local stage=$1 platform arch digest archive
  for platform in amd64 arm64; do
    case "$platform" in
      amd64) arch=x86_64; digest=d5bb8a55d95e9f3afd7d69460bf4cf3ec7e53a9d5d62883a205162ecf0316221 ;;
      arm64) arch=aarch64; digest=de48e57d6fa493c53e2da7b10ba1b6304709913895bf51afcab921d47a2c1e6d ;;
    esac
    archive="alpine-netboot-3.25.1-$arch.tar.gz"
    curl -fsSL --retry 3 "https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/$arch/$archive" -o "$stage/$archive"
    echo "$digest  $stage/$archive" | sha256sum -c -
    mkdir -p "$stage/$platform"
    tar -xzf "$stage/$archive" -C "$stage/$platform" --strip-components=1 \
      boot/vmlinuz-lts boot/initramfs-lts boot/modloop-lts
  done
}

install_graphical() {
  local stage=$1 pi=$2 destination=$3 platform
  for platform in amd64 arm64; do
    install -d -m 0755 "$destination/$platform"
    install -m 0644 "$stage/$platform/"{vmlinuz,initramfs,modloop}-lts "$destination/$platform/"
  done
  if (( pi )); then
    install -m 0644 /dev/null "$destination/pi5.enabled"
  fi
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
  [[ $EUID -eq 0 && -d /srv/pxe-homelab ]] || { echo "Run as root after server installation." >&2; exit 1; }
  pi=0
  case "$*" in
    --enable-pi) pi=1 ;;
    "") ;;
    *) echo "Usage: $0 [--enable-pi]" >&2; exit 2 ;;
  esac
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  stage_graphical "$tmp"
  install_graphical "$tmp" "$pi" /srv/pxe-homelab/client
fi
