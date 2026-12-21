# Installer compatibility

The catalog combines supported releases discovered from [official sources](sources.md) with local images. Boot clients default to compatible images. The graphical view can also display incompatible images for inspection. Generic ARM UEFI installers and Raspberry Pi disk images use different boot paths.

| Operating system | Target | Installation method | Network dependencies and limits |
| --- | --- | --- | --- |
| Debian | amd64, arm64 UEFI | Debian Installer netboot files and preseed | The approved download is the netboot kernel and initrd, about 50 MiB. The ISO is not downloaded. The installer uses a Debian mirror. |
| Ubuntu Server | amd64, arm64 UEFI | Live server ISO and NoCloud autoinstall | The client reads the ISO from the PXE server. Static addressing requires a MAC address. |
| Ubuntu Desktop (F6) | amd64, arm64 UEFI when published | Live desktop ISO and NoCloud autoinstall | Uses the Ubuntu profile with desktop media from 24.04 onwards. Allow RAM for the live ISO. |
| CentOS Stream (F6) | amd64, arm64 UEFI | Boot ISO and Kickstart | Uses the matching online Stream BaseOS repository. The installer image comes from the PXE server. |
| Arch Linux | amd64 UEFI | Official ISO and an installation script | Pacstrap uses package mirrors. The script creates an EFI partition and an ext4 root, and rejects removable disks. |
| Rocky Linux | amd64, arm64 UEFI | Boot ISO and Kickstart | The installer uses a matching online BaseOS repository. The installer image comes from the PXE server. Entries cached before this was added keep loading it online. |
| Proxmox VE | amd64, arm64 when published | Prepared ISO and TOML answers | Requires a compatible automated installer, static IPv4 and email. Uses one ext4 disk. |
| Proxmox Backup Server | amd64 when published | Prepared ISO and TOML answers | Same deployment requirements as Proxmox VE. |
| Raspberry Pi OS Desktop (F6) | Raspberry Pi 5, arm64 | XZ disk image and native Pi writer | Uses the Raspberry Pi OS first-boot profile. |
| Raspberry Pi OS Lite | Raspberry Pi 5, arm64 | XZ disk image and native Pi console | The Alpine environment retrieves packages at boot. |
| Ubuntu Server for Raspberry Pi | Raspberry Pi 5, arm64 | XZ disk image and cloud-init | The Alpine environment retrieves packages at boot. |

Availability varies with upstream releases. An architecture match alone cannot guarantee that a specific board, storage controller or network adapter will boot. The standard catalog offers the latest detected release per OS and architecture plus retained local versions. The [extended catalog](sources.md#extended-catalog) adds recent builds on demand. Newly added profiles require hardware validation. When a publisher reuses a version label for a different build, the new entry shows a short checksum suffix. The catalog does not mirror the full release history.

## Imported ISOs

Choose a family, architecture and version that match the file. The server accepts ISO 9660 images up to 32 GiB and calculates a local SHA-256 digest. Verify the publisher and signature independently before importing. An import can still fail at preparation time if its layout differs from the expected installer.

- **Debian** needs a supported installer kernel and initrd on the ISO. Some netinst images ask for local installation media. For network boot, prefer the official catalog entry with its matching netboot files.
- **Ubuntu Server** needs the live installer under `casper/`.
- **Arch Linux** needs the official amd64 image layout under `arch/`.
- **Rocky Linux** needs the boot ISO with `images/pxeboot/`. Enter the correct major version so the server can select the matching online repository.
- **Proxmox** needs an ISO compatible with automated installation. Preparation uses `xorriso` and `zstd`, plus disk space for a separate copy per job.

The ISO importer does not accept Pi disk images. Windows, arbitrary desktop images, legacy BIOS and 32-bit clients are outside the current support matrix.

## Before deploying

- Confirm the disk path on the target machine. Device names can change across boot environments.
- Review the regional defaults in [the answer templates](../internal/server/install.go). Several profiles use French locale or keyboard settings and the Europe/Paris time zone.
- Treat a Pi checksum error as a failed deployment. The client verifies the incoming stream after writing. Do not boot from a partially written or unverified disk.
- Test each new installer version on a disposable target. Catalog discovery and script generation tests cannot validate firmware, storage or the first boot.
