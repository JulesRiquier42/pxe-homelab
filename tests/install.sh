#!/usr/bin/env bash
set -euo pipefail
source deploy/host.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Keep these tests independent of the host's compiler and package manager.
(
  PATH=/nonexistent
  host_packages arch 1 1
  [[ " ${packages[*]} " == *" libarchive libisoburn "* && " ${packages[*]} " == *" dnsmasq go "* ]]
  for os in debian ubuntu; do
    host_packages "$os" 1 1
    [[ " ${packages[*]} " == *" libarchive-tools xorriso "* && " ${packages[*]} " == *" dnsmasq-base golang-go "* ]]
    host_packages "$os" 0 0
    [[ ${packages[*]} != *dnsmasq* && ${packages[*]} != *golang* ]]
  done
  if host_packages unknown 1 1 2>/dev/null; then exit 1; fi
)
pacman() {
  if [[ $1 == -Q ]]; then [[ $2 == curl ]]; else echo "$*"; fi
}
dpkg-query() {
  case "$3" in curl) echo installed ;; old) echo config-files ;; *) return 1 ;; esac
}
apt-get() { echo "$*"; }
missing_packages arch curl libisoburn
[[ ${missing[*]} == libisoburn ]]
[[ $(install_packages arch "${missing[@]}") == '-S --needed --noconfirm libisoburn' ]]
missing_packages debian curl old dnsmasq-base
[[ ${missing[*]} == 'old dnsmasq-base' ]]
[[ $(install_packages debian "${missing[@]}") == $'update\ninstall -y --no-install-recommends old dnsmasq-base' ]]

mkdir -p "$tmp/bin/linux-amd64" "$tmp/bin/linux-arm64"
if host_binary "$tmp" x86_64 2>/dev/null; then exit 1; fi
for arch in amd64 arm64; do touch "$tmp/bin/linux-$arch/pxe-homelab"; chmod +x "$tmp/bin/linux-$arch/pxe-homelab"; done
host_binary "$tmp" x86_64
[[ $binary == "$tmp/bin/linux-amd64/pxe-homelab" ]]
host_binary "$tmp" aarch64
[[ $binary == "$tmp/bin/linux-arm64/pxe-homelab" ]]
if host_binary "$tmp" riscv64 2>/dev/null; then exit 1; fi
touch "$tmp/go.mod"
host_binary "$tmp" x86_64
[[ $binary == "$tmp/bin/pxe-homelab" ]]

./deploy/install.sh --help > /dev/null
for option in --enable-pi --unknown; do
  if ./deploy/install.sh --dry-run "$option" 2>/dev/null; then exit 1; else [[ $? == 2 ]]; fi
done
for port in 0 80 1023 65536 invalid; do
  if PXE_PORT=$port ./deploy/install.sh --dry-run 2>/dev/null; then exit 1; else [[ $? == 2 ]]; fi
done
