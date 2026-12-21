#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
# /usr/sbin may be absent from an ordinary user's PATH on Debian.
export PATH="$PATH:/usr/sbin:/sbin"
source "$root/deploy/host.sh"
source "$root/deploy/network.sh"

usage() {
  cat <<'HELP'
Installation de PXE Homelab sur Arch Linux, Debian ou Ubuntu avec systemd.
  ./deploy/install.sh --dry-run --enable-proxy --enable-gui
  sudo ./deploy/install.sh --install-deps --enable-proxy --enable-gui

  --dry-run       Afficher les prérequis et le réseau sans rien installer.
  --install-deps  Installer les paquets manquants avec pacman ou apt-get.
  --enable-proxy  Activer le proxy DHCP et TFTP sur le LAN sélectionné.
  --enable-gui    Ajouter le client graphique en RAM.
  --enable-pi     Ajouter le démarrage du Pi 5 (nécessite --enable-proxy).
  --no-start      Préparer la migration sans activer ni démarrer les services.
  -h, --help      Afficher cette aide.

Par défaut, seul le serveur HTTP est installé. Le binaire est compilé si absent.
Réseau automatique ou PXE_INTERFACE, PXE_SERVER_IP, PXE_NETWORK, PXE_NETMASK.
PXE_PORT définit le port HTTP (8080 par défaut).
HELP
}

proxy=0
pi=0
gui=0
deps=0
dry_run=0
start=1
for arg in "$@"; do
  case "$arg" in
    --enable-proxy) proxy=1 ;;
    --enable-pi) pi=1 ;;
    --enable-gui) gui=1 ;;
    --install-deps) deps=1 ;;
    --dry-run) dry_run=1 ;;
    --no-start) start=0 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Option inconnue : $arg. Voir --help." >&2; exit 2 ;;
  esac
done
(( !pi || proxy )) || { echo "--enable-pi nécessite --enable-proxy pour le TFTP." >&2; exit 2; }
port=${PXE_PORT:-8080}
# The service runs unprivileged and cannot bind ports below 1024.
[[ "$port" =~ ^[0-9]{1,5}$ ]] && (( 10#$port >= 1024 && 10#$port <= 65535 )) || {
  echo "PXE_PORT doit être compris entre 1024 et 65535." >&2; exit 2;
}
port=$((10#$port))
if [[ -r /proc/sys/net/ipv4/ip_unprivileged_port_start ]] && (( port < $(</proc/sys/net/ipv4/ip_unprivileged_port_start) )); then
  echo "Le service utilise un compte non privilégié. Choisir un autre PXE_PORT, par exemple 8080." >&2
  exit 2
fi
(( dry_run || EUID == 0 )) || { echo "Exécuter avec sudo ou utiliser --dry-run." >&2; exit 1; }

source /etc/os-release
host_binary "$root" "$(uname -m)"
build=0
[[ -x $binary ]] || build=1
host_packages "$ID" "$proxy" "$build"
missing_packages "$ID" "${packages[@]}"
units=(pxe-homelab.service)
if (( proxy )); then units+=(pxe-homelab-proxy.service); fi
printf 'Hôte : %s\nServices : %s\n' "${PRETTY_NAME:-$ID}" "${units[*]}"
if (( build )); then echo "Compilation locale avec Go."; else echo "Binaire : $binary"; fi
if (( gui )); then echo "Client graphique UEFI activé."; fi
if (( pi )); then echo "Démarrage Raspberry Pi 5 activé."; fi
if (( !start )); then echo "Les services resteront arrêtés."; fi
if (( ${#missing[@]} )); then printf 'Paquets manquants : %s\n' "${missing[*]}"; fi

for unit in "${units[@]}"; do
  if [[ -e /etc/systemd/system/$unit || -L /etc/systemd/system/$unit ]]; then
    echo "$unit existe déjà. Voir la procédure de mise à jour dans README.md." >&2
    exit 1
  fi
done
if ! command -v systemctl >/dev/null || [[ ! -d /run/systemd/system ]]; then
  echo "systemd doit être actif dans le serveur, la VM ou le conteneur." >&2
  exit 1
fi

detect_network() {
  local routes addresses
  routes=$(ip -o -4 route show default) || return 1
  addresses=$(ip -o -4 addr show scope global) || return 1
  resolve_pxe_network "$routes" "$addresses" || return 1
  printf 'Réseau : %s, %s, masque %s\nConsole : http://%s:%s\n' "$iface" "$network" "$mask" "$ip" "$port"
  check_pxe_ports "$iface" "$ip" "$port" "$proxy"
}
# Fail before installing packages on an ambiguous LAN whenever ip is available.
iface=
if command -v ip >/dev/null && command -v ss >/dev/null; then
  detect_network
elif (( dry_run )); then
  echo "Réseau à vérifier après installation du paquet iproute2." >&2
  exit 1
fi
if (( dry_run )); then
  echo "Simulation terminée. Aucun changement effectué."
  exit 0
fi
if (( ${#missing[@]} )); then
  (( deps )) || { echo "Installer ces paquets ou relancer avec --install-deps." >&2; exit 1; }
  install_packages "$ID" "${missing[@]}"
fi
if [[ -z $iface ]]; then detect_network; fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
if (( build )); then
  binary="$tmp/pxe-homelab"
  build_server "$root" "$binary"
fi
if (( proxy )); then
  curl -fsSL --retry 3 https://github.com/ipxe/ipxe/releases/download/v2.0.0/ipxeboot.tar.gz -o "$tmp/ipxe.tar.gz"
  echo '01a526d4cc791fc30362259c609d6c506cc64a7bdff51b9a5eb788354e17eee1  '"$tmp/ipxe.tar.gz" | sha256sum -c -
  tar -xzf "$tmp/ipxe.tar.gz" -C "$tmp" ipxeboot/x86_64/ipxe.efi ipxeboot/arm64/ipxe.efi
fi
if (( pi )); then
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
id pxehomelab >/dev/null 2>&1 || useradd --system --gid pxehomelab --no-create-home --shell "$(command -v nologin)" pxehomelab
install -d -m 0755 /etc/pxe-homelab /srv/pxe-homelab
install -d -m 0700 -o pxehomelab -g pxehomelab /var/lib/pxe-homelab
install -D -m 0755 "$binary" /usr/local/bin/pxe-homelab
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
pid-file=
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
for unit in "${units[@]}"; do
  install -m 0644 "$root/deploy/$unit" "/etc/systemd/system/$unit"
done
systemctl daemon-reload
if (( !start )); then
  echo "Installation prête. Après la migration, exécuter sudo systemctl enable --now ${units[*]}"
  exit 0
fi
systemctl enable --now pxe-homelab.service
if ! curl --noproxy '*' -fs --retry 5 --retry-connrefused --retry-delay 1 --max-time 3 \
  -o "$tmp/menu" "http://$ip:$port/boot/menu?arch=amd64" || ! grep -q '^#!ipxe' "$tmp/menu"; then
  echo "Menu iPXE indisponible. Consulter sudo journalctl -u pxe-homelab." >&2
  exit 1
fi
if (( proxy )); then
  systemctl enable --now pxe-homelab-proxy.service
  systemctl is-active --quiet pxe-homelab-proxy.service || {
    echo "Proxy indisponible. Consulter sudo journalctl -u pxe-homelab-proxy." >&2
    exit 1
  }
fi
echo "Console : http://$ip:$port"
echo "Mot de passe initial : sudo cat /var/lib/pxe-homelab/bootstrap-password"
if (( pi )); then
  echo "Configurer l’EEPROM du Pi avec TFTP_IP=$ip et TFTP_PREFIX=1, TFTP_PREFIX_STR=pi5/."
fi
