#!/usr/bin/env bash
# Host packages only. The operating systems offered to PXE clients are independent.
host_packages() {
  local os=$1 proxy=$2 build=$3
  local archive iso dns compiler
  case "$os" in
    arch) archive=libarchive; iso=libisoburn; dns=dnsmasq; compiler=go ;;
    debian|ubuntu) archive=libarchive-tools; iso=xorriso; dns=dnsmasq-base; compiler=golang-go ;;
    *) echo "Distribution non prise en charge : $os. Utiliser Arch Linux, Debian ou Ubuntu avec systemd." >&2; return 1 ;;
  esac
  packages=("$archive" "$iso" openssl zstd curl ca-certificates iproute2 tar gzip)
  if (( proxy )); then packages+=("$dns"); fi
  if (( build )) && ! command -v go >/dev/null; then packages+=("$compiler"); fi
}

missing_packages() {
  local os=$1 package
  shift
  missing=()
  for package in "$@"; do
    if [[ $os == arch ]]; then
      pacman -Q "$package" >/dev/null 2>&1 || missing+=("$package")
    else
      [[ $(dpkg-query -W -f='${db:Status-Status}' "$package" 2>/dev/null) == installed ]] || missing+=("$package")
    fi
  done
}

install_packages() {
  local os=$1
  shift
  if [[ $os == arch ]]; then
    pacman -S --needed --noconfirm "$@"
  else
    apt-get update
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends "$@"
  fi
}

host_binary() {
  local root=$1 machine=$2
  if [[ -f $root/go.mod ]]; then
    binary="$root/bin/pxe-homelab"
  else
    case "$machine" in
      x86_64) binary="$root/bin/linux-amd64/pxe-homelab" ;;
      aarch64|arm64) binary="$root/bin/linux-arm64/pxe-homelab" ;;
      *) echo "Archive incompatible avec $machine. Compiler depuis les sources." >&2; return 1 ;;
    esac
    [[ -x $binary ]] || { echo "Binaire absent pour $machine. Vérifier l’archive." >&2; return 1; }
  fi
}

build_server() {
  local root=$1 destination=$2
  echo "Compilation du serveur…"
  (cd "$root" && GOWORK=off CGO_ENABLED=0 go build -buildvcs=false -trimpath -o "$destination" ./cmd/pxe-homelab) || {
    echo "Vérifier la version de Go (1.24 minimum) ou utiliser l’archive produite par make bundle." >&2
    return 1
  }
}
