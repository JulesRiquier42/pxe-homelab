# Changelog

## Unreleased

- Install on Arch Linux, Debian or Ubuntu with optional dependency installation and automatic compilation. Preview the selected LAN and local port conflicts with `--dry-run`.
- Build a portable Linux bundle for amd64 and arm64. Use `--no-start` to stage a VM or LXC migration before switching the PXE proxy.

- Redesign the web console around live installation monitoring. Overview lists failures and active jobs first, separates catalog warnings from installation errors and flags interrupted updates.
- Filter log entries by severity and message. Use the responsive navigation on smaller screens and turn off single-key shortcuts in keyboard help.
- Bring the same visual language to the four-step GTK client. Switch themes with F4, review the target before submission and return to the form without losing non-sensitive settings. Editing clears the password and download approval.
- Check required fields and password length locally before submitting a graphical installation plan. Keep the final disk-specific erase confirmation.

- Search by name and version in the graphical PXE client. Filter by architecture and cache status, then choose a specific release with the keyboard.
- Add opt-in publisher discovery with F6, including CentOS Stream, Ubuntu Desktop and Raspberry Pi OS Desktop. Preserve explicit per-image download approval and platform checks.

- Add an optional full-screen Alpine GTK client for UEFI and Pi 5. Include branded OS cards, keyboard controls, disk and network detection, transfer progress, a live log and a final disk-specific confirmation.
- Reuse UEFI installer parameters for kexec and provide a single-use iPXE recovery code. Read plain-text Pi installation acknowledgements correctly.

- Add light and dark themes and English and French controls to the sign-in page and console. Browser preferences persist locally.
- Add keyboard navigation, shortcuts, accessible dialog focus and a keyboard help panel. Preserve focus and form input during live updates.
- Offer bilingual boot menus and keyboard shortcuts in iPXE, plus language selection and numbered disk choices on Raspberry Pi 5.

- Detect the installation network from local IPv4 settings and use loopback for standalone development.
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
