#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
proxy=0
pi=0
gui=0
deps=0
for arg in "$@"; do
  case "$arg" in
    --enable-proxy) proxy=1 ;;
    --enable-pi) pi=1 ;;
    --enable-gui) gui=1 ;;
    --install-deps) deps=1 ;;
    *) echo "Option inconnue : $arg" >&2; exit 2 ;;
  esac
done
[[ $EUID -eq 0 ]] || { echo "Exécuter avec sudo ou pkexec." >&2; exit 1; }
[[ -x "$root/bin/pxe-homelab" ]] || { echo "Exécuter make build avant l’installation." >&2; exit 1; }
[[ ! -e /etc/systemd/system/pxe-homelab.service ]] || {
  echo "Installation existante. Voir la procédure de mise à jour dans README.md." >&2; exit 1;
}
port=${PXE_PORT:-8080}
# The service runs unprivileged and cannot bind ports below 1024.
[[ "$port" =~ ^[0-9]{1,5}$ ]] && (( 10#$port >= 1024 && 10#$port <= 65535 )) || {
  echo "PXE_PORT doit être compris entre 1024 et 65535." >&2; exit 2;
}

packages=(libarchive openssl xorriso zstd curl iproute2)
(( proxy == 0 )) || packages+=(dnsmasq)
missing=()
for package in "${packages[@]}"; do
  pacman -Q "$package" >/dev/null 2>&1 || missing+=("$package")
done
if (( ${#missing[@]} )); then
  if (( deps )); then
    pacman -S --needed --noconfirm "${missing[@]}"
  else
    printf 'Paquets manquants : %s\n' "${missing[*]}" >&2
    echo "Installer ces paquets ou relancer avec --install-deps." >&2; exit 1
  fi
fi
# shellcheck source=network.sh
source "$root/deploy/network.sh"
resolve_pxe_network "$(ip -o -4 route show default)" "$(ip -o -4 addr show scope global)"
printf 'Deployment interface %s, server %s, network %s, mask %s\n' "$iface" "$ip" "$network" "$mask"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
if (( proxy )); then
  curl -fsSL --retry 3 https://github.com/ipxe/ipxe/releases/download/v2.0.0/ipxeboot.tar.gz -o "$tmp/ipxe.tar.gz"
  echo '01a526d4cc791fc30362259c609d6c506cc64a7bdff51b9a5eb788354e17eee1  '"$tmp/ipxe.tar.gz" | sha256sum -c -
  tar -xzf "$tmp/ipxe.tar.gz" -C "$tmp" ipxeboot/x86_64/ipxe.efi ipxeboot/arm64/ipxe.efi
fi
if (( pi )); then
  (( proxy )) || { echo "--enable-pi nécessite --enable-proxy pour le TFTP." >&2; exit 1; }
  curl -fsSL --retry 3 https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/aarch64/alpine-rpi-3.25.1-aarch64.tar.gz -o "$tmp/alpine.tar.gz"
  echo 'cadf5b1ceae665537c3daac0b3e822af6849387c351d6fb6167e28719978ba32  '"$tmp/alpine.tar.gz" | sha256sum -c -
  mkdir "$tmp/alpine"
  tar -xzf "$tmp/alpine.tar.gz" -C "$tmp/alpine"
fi

if (( gui )); then
  source "$root/deploy/graphical.sh"
  stage_graphical "$tmp"
fi

getent group pxehomelab >/dev/null || groupadd --system pxehomelab
id pxehomelab >/dev/null 2>&1 || useradd --system --gid pxehomelab --no-create-home --shell /usr/bin/nologin pxehomelab
install -d -m 0755 /etc/pxe-homelab /srv/pxe-homelab
install -d -m 0700 -o pxehomelab -g pxehomelab /var/lib/pxe-homelab
install -m 0755 "$root/bin/pxe-homelab" /usr/local/bin/pxe-homelab
install -m 0644 "$root/deploy/pxe-homelab.service" /etc/systemd/system/pxe-homelab.service
printf 'PXE_LISTEN=%s:%s\nPXE_BASE_URL=http://%s:%s\n' "$ip" "$port" "$ip" "$port" > /etc/pxe-homelab/service.env
chmod 0644 /etc/pxe-homelab/service.env

if (( proxy )); then
  install -d -m 0755 /srv/pxe-homelab/tftp
  install -m 0644 "$tmp/ipxeboot/x86_64/ipxe.efi" /srv/pxe-homelab/tftp/x86_64.efi
  install -m 0644 "$tmp/ipxeboot/arm64/ipxe.efi" /srv/pxe-homelab/tftp/arm64.efi
  printf '#!ipxe\nchain --replace http://%s:%s/boot/menu?arch=${buildarch}\n' "$ip" "$port" > /srv/pxe-homelab/tftp/autoexec.ipxe
  chmod 0644 /srv/pxe-homelab/tftp/autoexec.ipxe
  cat > /etc/pxe-homelab/dnsmasq.conf <<CONF
port=0
interface=$iface
bind-interfaces
no-resolv
no-hosts
dhcp-range=$network,proxy,$mask
enable-tftp
tftp-root=/srv/pxe-homelab/tftp
pxe-service=x86-64_EFI,PXE Homelab x86_64,x86_64.efi
pxe-service=BC_EFI,PXE Homelab UEFI,x86_64.efi
pxe-service=ARM64_EFI,PXE Homelab ARM64,arm64.efi
log-dhcp
CONF
  dnsmasq --test --conf-file=/etc/pxe-homelab/dnsmasq.conf
  install -m 0644 "$root/deploy/pxe-homelab-proxy.service" /etc/systemd/system/pxe-homelab-proxy.service
fi
if (( pi )); then
  pi_dir=/srv/pxe-homelab/tftp/pi5
  install -d -m 0755 "$pi_dir/boot" /srv/pxe-homelab/pi
  cp -a "$tmp/alpine/"*.dtb "$tmp/alpine/"*.elf "$tmp/alpine/"*.dat "$pi_dir/"
  [[ ! -d "$tmp/alpine/overlays" ]] || cp -a "$tmp/alpine/overlays" "$pi_dir/"
  install -m 0644 "$tmp/alpine/boot/vmlinuz-rpi" "$tmp/alpine/boot/initramfs-rpi" "$pi_dir/boot/"
  install -m 0644 "$tmp/alpine/boot/modloop-rpi" /srv/pxe-homelab/pi/modloop-rpi
  cat > "$pi_dir/config.txt" <<CONF
arm_64bit=1
kernel=boot/vmlinuz-rpi
initramfs boot/initramfs-rpi followkernel
CONF
  if (( gui )); then
    echo "dtoverlay=vc4-kms-v3d-pi5" >> "$pi_dir/config.txt"
  fi
  printf 'modules=loop,squashfs,sd-mod,usb-storage ip=dhcp alpine_repo=http://dl-cdn.alpinelinux.org/alpine/v3.25/main modloop=http://%s:%s/pi/modloop-rpi apkovl=http://%s:%s/pi/bootstrap.apkovl.tar.gz console=tty1\n' "$ip" "$port" "$ip" "$port" > "$pi_dir/cmdline.txt"
  chmod -R a+rX /srv/pxe-homelab
fi
if (( gui )); then
  install_graphical "$tmp" "$pi" /srv/pxe-homelab/client
fi
systemctl daemon-reload
systemctl enable --now pxe-homelab.service
(( proxy == 0 )) || systemctl enable --now pxe-homelab-proxy.service
echo "Console : http://$ip:$port"
echo "Mot de passe initial : sudo cat /var/lib/pxe-homelab/bootstrap-password"
if (( pi )); then
  echo "Configurer l’EEPROM du Pi avec TFTP_IP=$ip et TFTP_PREFIX=1, TFTP_PREFIX_STR=pi5/."
fi
