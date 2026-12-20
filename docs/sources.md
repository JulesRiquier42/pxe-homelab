# Release sources and technical references

## Catalog metadata

The server reads publisher indexes and SHA-256 lists over HTTPS. These requests discover available images without transferring ISO or disk image payloads. An approved download uses the checksum supplied by the publisher. Publisher GPG signatures are not verified automatically.

| Family | Official sources |
| --- | --- |
| Debian | [CD images](https://cdimage.debian.org/debian-cd/current/) and [Debian Installer netboot files](https://deb.debian.org/debian/dists/stable/main/) |
| Ubuntu Server and Ubuntu Server for Pi | [Ubuntu Releases](https://releases.ubuntu.com/) and [Ubuntu CD Image](https://cdimage.ubuntu.com/releases/) |
| Arch Linux | [Latest ISO directory](https://geo.mirror.pkgbuild.com/iso/latest/) |
| Rocky Linux | [Distribution and repository index](https://download.rockylinux.org/pub/rocky/) |
| Proxmox VE and Proxmox Backup Server | [Proxmox ISO index](https://enterprise.proxmox.com/iso/) |
| Raspberry Pi OS Lite | [64-bit disk image archive](https://downloads.raspberrypi.com/raspios_lite_arm64/images/) |

See [catalog discovery](../internal/server/catalog.go) for filename patterns and [server installation](../deploy/install.sh) for the pinned iPXE and Alpine boot archives and their SHA-256 checksums.

## Technical references

- [iPXE project](https://ipxe.org), [chainloading](https://ipxe.org/howto/chainloading), [menu selection](https://ipxe.org/cmd/choose), [keyboard shortcuts and form fields](https://ipxe.org/cmd/item) and [console colors](https://ipxe.org/cmd/cpair)
- [dnsmasq manual](https://thekelleys.org.uk/dnsmasq/docs/dnsmasq-man.html)
- [Debian preseed](https://wiki.debian.org/DebianInstaller/Preseed/)
- [Ubuntu autoinstall](https://canonical-subiquity.readthedocs-hosted.com/en/latest/intro-to-autoinstall.html)
- [Proxmox installer](https://github.com/proxmox/pve-installer)
- [Raspberry Pi bootloader configuration](https://www.raspberrypi.com/documentation/computers/raspberry-pi.html#raspberry-pi-bootloader-configuration)
- [Raspberry Pi OS initial user configuration](https://www.raspberrypi.com/news/raspberry-pi-bullseye-update-april-2022/)
- [Alpine Linux downloads](https://www.alpinelinux.org/downloads/)
