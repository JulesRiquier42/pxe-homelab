# Changelog

## Unreleased

- Require an explicit download choice for uncached OS images. Catalog refreshes retrieve metadata only.
- Show compatible local and remote images in the iPXE and native Raspberry Pi catalogs. Operators can decline, choose another release or approve one download when submitting the plan.
- Display server download progress on the boot client. Reuse prepared images without downloading them again.
- Separate manual image downloads from browser-based deployments. The web installation form now accepts local images only.
- Replace host-specific documentation with an English setup guide, configurable network examples and a compatibility matrix.

## 0.1.0

- Added the authenticated web console, live log and official release catalog.
- Added SHA-256 verification, image caching and unattended installer preparation.
- Added iPXE menus and optional proxy DHCP and TFTP services.
- Added native Raspberry Pi 5 deployment for Raspberry Pi OS Lite and Ubuntu Server.
- Added Arch Linux systemd units and operational documentation.
