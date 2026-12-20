package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Plan struct {
	Release  string `json:"release"`
	Host     string `json:"host"`
	Domain   string `json:"domain"`
	User     string `json:"user"`
	Password string `json:"password,omitempty"`
	Hash     string `json:"-"`
	Disk     string `json:"disk"`
	CIDR     string `json:"cidr"`
	Gateway  string `json:"gateway"`
	DNS      string `json:"dns"`
	MAC      string `json:"mac"`
	Email    string `json:"email"`
	Confirm  string `json:"confirm"`
}

var hostRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,61}[a-z0-9]$|^[a-z]$`)
var domainRE = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,250}[a-z0-9]$`)
var userRE = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,30}$`)
var diskRE = regexp.MustCompile(`^/dev/(sd[a-z]+|vd[a-z]+|nvme[0-9]+n[0-9]+|mmcblk[0-9]+)$`)
var macRE = regexp.MustCompile(`(?i)^([0-9a-f]{2}:){5}[0-9a-f]{2}$`)
var emailRE = regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)

func validatePlan(p *Plan, osName string) error {
	if !hostRE.MatchString(p.Host) || !domainRE.MatchString(p.Domain) || !strings.Contains(p.Domain, ".") || strings.Contains(p.Domain, "..") {
		return fmt.Errorf("hostname ou domaine invalide")
	}
	if !userRE.MatchString(p.User) || p.User == "root" {
		return fmt.Errorf("nom d’utilisateur invalide")
	}
	if !diskRE.MatchString(p.Disk) {
		return fmt.Errorf("disque invalide, exemple /dev/nvme0n1")
	}
	if p.Confirm != "ERASE" {
		return fmt.Errorf("confirmation ERASE requise")
	}
	if len(p.Password) < 12 || len(p.Password) > 256 || strings.ContainsAny(p.Password, "\r\n\x00") {
		return fmt.Errorf("mot de passe de 12 à 256 caractères requis")
	}
	if p.MAC != "" && !macRE.MatchString(p.MAC) {
		return fmt.Errorf("adresse MAC invalide")
	}
	if p.CIDR != "" {
		if (osName == "ubuntu" || osName == "ubuntu-desktop") && p.MAC == "" {
			return fmt.Errorf("MAC réseau requis pour Ubuntu avec IP statique")
		}
		ip, n, e := net.ParseCIDR(p.CIDR)
		if e != nil || ip.To4() == nil || ip.IsUnspecified() || ip.Equal(n.IP) {
			return fmt.Errorf("CIDR IPv4 invalide")
		}
		if net.ParseIP(p.Gateway).To4() == nil || net.ParseIP(p.DNS).To4() == nil {
			return fmt.Errorf("passerelle et DNS IPv4 requis")
		}
	} else if p.Gateway != "" || p.DNS != "" {
		return fmt.Errorf("CIDR requis pour le réseau statique")
	}
	if osName == "pve" || osName == "pbs" {
		if p.CIDR == "" || !emailRE.MatchString(p.Email) {
			return fmt.Errorf("Proxmox exige une IP statique et un e-mail valide")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "openssl", "passwd", "-6", "-stdin")
	cmd.Stdin = strings.NewReader(p.Password + "\n")
	b, e := cmd.Output()
	if e != nil {
		return fmt.Errorf("hachage du mot de passe impossible, vérifier openssl")
	}
	p.Hash = strings.TrimSpace(string(b))
	p.Password = ""
	if !strings.HasPrefix(p.Hash, "$6$") {
		return fmt.Errorf("hachage invalide")
	}
	return nil
}
func quote(s string) string { b, _ := json.Marshal(s); return string(b) }
func maskFor(cidr string) string {
	_, n, _ := net.ParseCIDR(cidr)
	if n == nil {
		return ""
	}
	return net.IP(n.Mask).String()
}
func seedFor(p Plan, osName, base, token string) string {
	switch osName {
	case "debian":
		netcfg := ""
		if p.CIDR != "" {
			ip, _, _ := net.ParseCIDR(p.CIDR)
			netcfg = fmt.Sprintf("d-i netcfg/disable_autoconfig boolean true\nd-i netcfg/get_ipaddress string %s\nd-i netcfg/get_netmask string %s\nd-i netcfg/get_gateway string %s\nd-i netcfg/get_nameservers string %s\nd-i netcfg/confirm_static boolean true\n", ip, maskFor(p.CIDR), p.Gateway, p.DNS)
		}
		return fmt.Sprintf(`d-i debian-installer/locale string fr_FR.UTF-8
d-i keyboard-configuration/xkb-keymap select fr
d-i netcfg/get_hostname string %s
d-i netcfg/get_domain string %s
%s
d-i mirror/country string manual
d-i mirror/http/hostname string deb.debian.org
d-i mirror/http/directory string /debian
d-i mirror/http/proxy string
d-i passwd/root-login boolean false
d-i passwd/user-fullname string %s
d-i passwd/username string %s
d-i passwd/user-password-crypted password %s
d-i clock-setup/utc boolean true
d-i time/zone string Europe/Paris
d-i partman-auto/disk string %s
d-i partman-auto/method string regular
d-i partman-auto/choose_recipe select atomic
d-i partman-partitioning/confirm_write_new_label boolean true
d-i partman/choose_partition select finish
d-i partman/confirm boolean true
d-i partman/confirm_nooverwrite boolean true
d-i pkgsel/include string openssh-server sudo
d-i grub-installer/only_debian boolean true
d-i grub-installer/bootdev string %s
d-i preseed/early_command string wget -q -O /dev/null '%s/report/%s/start' || true; wget -q -O /tmp/pxe-watch '%s/agent/%s' && sh /tmp/pxe-watch >/dev/null 2>&1 &
d-i preseed/late_command string wget -q -O /dev/null '%s/report/%s/finish' || true
d-i finish-install/reboot_in_progress note
`, p.Host, p.Domain, netcfg, p.User, p.User, p.Hash, p.Disk, p.Disk, base, token, base, token, base, token)
	case "ubuntu", "ubuntu-desktop":
		netcfg := any(nil)
		if p.CIDR != "" {
			match := map[string]any{"name": "en*"}
			if p.MAC != "" {
				match = map[string]any{"macaddress": p.MAC}
			}
			netcfg = map[string]any{"version": 2, "ethernets": map[string]any{"lan": map[string]any{"match": match, "addresses": []string{p.CIDR}, "routes": []any{map[string]string{"to": "default", "via": p.Gateway}}, "nameservers": map[string]any{"addresses": []string{p.DNS}}}}}
		}
		cfg := map[string]any{"version": 1, "locale": "fr_FR.UTF-8", "keyboard": map[string]string{"layout": "fr"}, "timezone": "Europe/Paris", "identity": map[string]string{"hostname": p.Host, "username": p.User, "password": p.Hash}, "ssh": map[string]any{"install-server": true}, "storage": map[string]any{"layout": map[string]any{"name": "direct", "match": map[string]string{"path": p.Disk}}}, "early-commands": []string{fmt.Sprintf("wget -q -O /dev/null %s/report/%s/start || true; wget -q -O /tmp/pxe-watch %s/agent/%s && sh /tmp/pxe-watch >/dev/null 2>&1 &", base, token, base, token)}, "late-commands": []string{fmt.Sprintf("wget -q -O /dev/null %s/report/%s/finish || true", base, token)}}
		if netcfg != nil {
			cfg["network"] = netcfg
		}
		b, _ := json.Marshal(map[string]any{"autoinstall": cfg})
		return "#cloud-config\n" + string(b) + "\n"
	case "rocky", "centos":
		ipcfg := "--bootproto=dhcp --activate"
		if p.CIDR != "" {
			ip, n, _ := net.ParseCIDR(p.CIDR)
			ipcfg = fmt.Sprintf("--bootproto=static --ip=%s --netmask=%s --gateway=%s --nameserver=%s --activate", ip, net.IP(n.Mask), p.Gateway, p.DNS)
		}
		dev := "link"
		if p.MAC != "" {
			dev = p.MAC
		}
		return fmt.Sprintf(`text
reboot
lang fr_FR.UTF-8
keyboard --xlayouts='fr'
timezone Europe/Paris --utc
network --device=%s %s --hostname=%s.%s
rootpw --lock
user --name=%s --password=%s --iscrypted --groups=wheel
ignoredisk --only-use=%s
clearpart --all --initlabel --drives=%s
autopart
bootloader --boot-drive=%s
%%packages
@^minimal-environment
openssh-server
sudo
%%end
%%pre
curl -fsS %s/report/%s/start || true
%%end
%%post
curl -fsS %s/report/%s/finish || true
%%end
`, dev, ipcfg, p.Host, p.Domain, p.User, p.Hash, strings.TrimPrefix(p.Disk, "/dev/"), strings.TrimPrefix(p.Disk, "/dev/"), strings.TrimPrefix(p.Disk, "/dev/"), base, token, base, token)
	case "pve", "pbs":
		return fmt.Sprintf(`[global]
keyboard = "fr"
country = "fr"
fqdn = %s
mailto = %s
timezone = "Europe/Paris"
root-password-hashed = %s

[network]
source = "from-answer"
cidr = %s
gateway = %s
dns = %s

[disk-setup]
filesystem = "ext4"
disk-list = [%s]
`, quote(p.Host+"."+p.Domain), quote(p.Email), quote(p.Hash), quote(p.CIDR), quote(p.Gateway), quote(p.DNS), quote(strings.TrimPrefix(p.Disk, "/dev/")))
	case "arch":
		netcmd := ""
		if p.CIDR != "" {
			match := "Name=en*"
			if p.MAC != "" {
				match = "MACAddress=" + p.MAC
			}
			netcmd = fmt.Sprintf("cat > /mnt/etc/systemd/network/20-lan.network <<'NET'\n[Match]\n%s\n[Network]\nAddress=%s\nGateway=%s\nDNS=%s\nNET", match, p.CIDR, p.Gateway, p.DNS)
		} else {
			netcmd = "printf '[Match]\\nName=en*\\n[Network]\\nDHCP=yes\\n' > /mnt/etc/systemd/network/20-lan.network"
		}
		return fmt.Sprintf(`#!/usr/bin/env bash
set -euo pipefail
exec > >(tee -a /var/log/pxe-install.log) 2>&1
report() { curl -fsS "%s/report/%s/$1" >/dev/null || true; }
trap 'report failed' ERR
disk=%s
[[ -d /sys/firmware/efi/efivars ]] || { echo "UEFI requis"; exit 1; }
[[ -b "$disk" && "$(lsblk -dn -o TYPE "$disk")" == disk ]] || { echo "Disque invalide"; exit 1; }
[[ "$(lsblk -dn -o RM "$disk")" == 0 ]] || { echo "Disque amovible refusé"; exit 1; }
report start
sgdisk --zap-all "$disk"
sgdisk -n 1:0:+1G -t 1:ef00 -n 2:0:0 -t 2:8300 "$disk"
partprobe "$disk"; udevadm settle
if [[ "$disk" == *[0-9] ]]; then esp="${disk}p1"; root="${disk}p2"; else esp="${disk}1"; root="${disk}2"; fi
mkfs.fat -F32 "$esp"; mkfs.ext4 -F "$root"
mount "$root" /mnt
mkdir -p /mnt/boot
mount "$esp" /mnt/boot
pacstrap -K /mnt base linux linux-firmware sudo openssh networkmanager
genfstab -U /mnt >> /mnt/etc/fstab
echo %s > /mnt/etc/hostname
ln -sf /usr/share/zoneinfo/Europe/Paris /mnt/etc/localtime
arch-chroot /mnt hwclock --systohc
echo 'fr_FR.UTF-8 UTF-8' >> /mnt/etc/locale.gen
arch-chroot /mnt locale-gen
echo 'LANG=fr_FR.UTF-8' > /mnt/etc/locale.conf
arch-chroot /mnt useradd -m -G wheel -s /bin/bash %s
printf '%%s:%%s\n' %s %s | arch-chroot /mnt chpasswd -e
echo '%%wheel ALL=(ALL:ALL) ALL' > /mnt/etc/sudoers.d/10-wheel
chmod 440 /mnt/etc/sudoers.d/10-wheel
%s
arch-chroot /mnt systemctl enable systemd-networkd systemd-resolved sshd
arch-chroot /mnt bootctl install
rootuuid=$(blkid -s UUID -o value "$root")
mkdir -p /mnt/boot/loader/entries
printf 'default arch.conf\ntimeout 3\n' > /mnt/boot/loader/loader.conf
printf 'title Arch Linux\nlinux /vmlinuz-linux\ninitrd /initramfs-linux.img\noptions root=UUID=%%s rw\n' "$rootuuid" > /mnt/boot/loader/entries/arch.conf
sync
report finish
echo "Installation terminée. Redémarrer depuis le disque."
`, base, token, quote(p.Disk), p.Host, p.User, p.User, "'"+p.Hash+"'", netcmd)
	}
	return ""
}
func installer(p Plan, r Release, base, token string) bootSpec {
	prefix := fmt.Sprintf("%s/media/%s", base, r.ID)
	seed := base + "/seed/" + token
	switch r.OS {
	case "debian":
		args := ""
		if p.CIDR != "" {
			ip, _, _ := net.ParseCIDR(p.CIDR)
			args = fmt.Sprintf(" netcfg/disable_autoconfig=true netcfg/get_ipaddress=%s netcfg/get_netmask=%s netcfg/get_gateway=%s netcfg/get_nameservers=%s netcfg/confirm_static=true", ip, maskFor(p.CIDR), p.Gateway, p.DNS)
		}
		return bootSpec{"Debian", prefix + "/boot/linux", "auto=true priority=critical url=" + seed + " debian-installer/locale=fr_FR.UTF-8" + args, prefix + "/boot/initrd.gz", ""}
	case "ubuntu", "ubuntu-desktop":
		return bootSpec{"Ubuntu", prefix + "/boot/vmlinuz", "ip=dhcp url=" + prefix + "/image.iso autoinstall ds=nocloud-net;s=" + seed + "/ ---", prefix + "/boot/initrd", ""}
	case "rocky", "centos":
		name := "Rocky"
		if r.OS == "centos" {
			name = "CentOS Stream"
		}
		// Anaconda appends images/install.img to this URL. Without it, stage2 comes
		// from the online repository, which may be newer than the cached kernel.
		stage2 := ""
		if r.Stage2 {
			stage2 = " inst.stage2=" + prefix + "/boot"
		}
		return bootSpec{name, prefix + "/boot/vmlinuz", "ip=dhcp inst.repo=" + r.Repo + stage2 + " inst.ks=" + seed, prefix + "/boot/initrd.img", ""}
	case "arch":
		return bootSpec{"Arch", prefix + "/tree/arch/boot/x86_64/vmlinuz-linux", "ip=dhcp archisobasedir=arch archiso_http_srv=" + prefix + "/tree/ script=" + seed, prefix + "/tree/arch/boot/x86_64/initramfs-linux.img", ""}
	case "pve", "pbs":
		job := base + "/job-media/" + token
		return bootSpec{"Proxmox", job + "/vmlinuz", "initrd=initrd.img splash=silent proxmox-start-auto-installer", job + "/initrd.img", job + "/proxmox.iso"}
	}
	return bootSpec{}
}

type bootSpec struct {
	Name   string `json:"name"`
	Kernel string `json:"kernel"`
	Args   string `json:"args"`
	Initrd string `json:"initrd"`
	ISO    string `json:"iso,omitempty"`
}

func bootScript(p Plan, r Release, base, token string) string {
	spec := installer(p, r, base, token)
	if spec.Kernel == "" {
		return "#!ipxe\necho Unsupported installer\nexit\n"
	}
	extra := ""
	if spec.ISO != "" {
		extra = "initrd " + spec.ISO + " proxmox.iso\n"
	}
	return fmt.Sprintf("#!ipxe\necho %s installer\nkernel %s %s\ninitrd %s\n%sboot\n", spec.Name, spec.Kernel, spec.Args, spec.Initrd, extra)
}
func prepareMedia(ctx context.Context, dir string, r Release) error {
	if e := os.MkdirAll(filepath.Join(dir, "boot"), 0700); e != nil {
		return e
	}
	image := filepath.Join(dir, "image.iso")
	if netboot(r) || r.OS == "pve" || r.OS == "pbs" {
		return nil
	}
	list, e := exec.CommandContext(ctx, "bsdtar", "-tf", image).Output()
	if e != nil {
		return fmt.Errorf("lecture ISO impossible avec bsdtar: %w", e)
	}
	paths := map[string]string{}
	for _, line := range strings.Split(string(list), "\n") {
		paths[strings.TrimPrefix(line, "./")] = line
	}
	extract := func(candidates []string, dst string) error {
		for _, c := range candidates {
			if original, ok := paths[c]; ok {
				f, e := os.Create(filepath.Join(dir, "boot", dst))
				if e != nil {
					return e
				}
				cmd := exec.CommandContext(ctx, "bsdtar", "-xOf", image, original)
				cmd.Stdout = f
				e = cmd.Run()
				if ce := f.Close(); e == nil {
					e = ce
				}
				return e
			}
		}
		return fmt.Errorf("fichier de démarrage absent de l’ISO : %s", strings.Join(candidates, ", "))
	}
	switch r.OS {
	case "ubuntu", "ubuntu-desktop":
		if e = extract([]string{"casper/vmlinuz", "casper/vmlinuz.efi"}, "vmlinuz"); e != nil {
			return e
		}
		return extract([]string{"casper/initrd", "casper/initrd.lz"}, "initrd")
	case "debian":
		if e = extract([]string{"install.amd/vmlinuz", "install.a64/vmlinuz", "install.arm/vmlinuz"}, "linux"); e != nil {
			return e
		}
		return extract([]string{"install.amd/initrd.gz", "install.a64/initrd.gz", "install.arm/initrd.gz"}, "initrd.gz")
	case "rocky", "centos":
		if e = extract([]string{"images/pxeboot/vmlinuz"}, "vmlinuz"); e != nil {
			return e
		}
		if e = extract([]string{"images/pxeboot/initrd.img"}, "initrd.img"); e != nil {
			return e
		}
		if _, ok := paths["images/install.img"]; !ok {
			return nil
		}
		if e = os.MkdirAll(filepath.Join(dir, "boot/images"), 0700); e != nil {
			return e
		}
		return extract([]string{"images/install.img"}, "images/install.img")
	case "arch":
		tree := filepath.Join(dir, "tree")
		if e = os.MkdirAll(tree, 0700); e != nil {
			return e
		}
		return exec.CommandContext(ctx, "bsdtar", "-xf", image, "-C", tree, "arch").Run()
	}
	return fmt.Errorf("distribution inconnue")
}
func prepareProxmox(ctx context.Context, assistant, image, out, answerURL string) error {
	if assistant == "" {
		return prepareProxmoxNative(ctx, image, out, answerURL)
	}
	if e := os.MkdirAll(out, 0700); e != nil {
		return e
	}
	cmd := exec.CommandContext(ctx, assistant, "prepare-iso", "--pxe", "--fetch-from", "http", "--url", answerURL, "--output", out, image)
	// The helper prints paths and progress, which may contain the answer URL.
	if e := cmd.Run(); e != nil {
		return fmt.Errorf("préparation Proxmox échouée (%v), vérifier l’assistant, xorriso et l’espace disque", e)
	}
	files, e := filepath.Glob(filepath.Join(out, "*.iso"))
	if e != nil || len(files) != 1 {
		return fmt.Errorf("ISO Proxmox préparée introuvable")
	}
	return os.Rename(files[0], filepath.Join(out, "proxmox.iso"))
}
