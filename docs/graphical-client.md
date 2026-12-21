# Graphical PXE client

The optional graphical client runs on the target machine. Alpine Linux loads into RAM and starts a full-screen GTK 3 application on Xorg. The Arch server stores installer media and prepares the installation. Use a keyboard and a display on the target. No desktop, local OS or browser is required on that machine.

## Enable it

On a fresh Arch server, follow the [network and dependency instructions](../README.md#install-the-server) and add the graphical option.

```bash
make build
sudo ./deploy/install.sh --install-deps --enable-proxy --enable-pi --enable-gui
```

Omit `--enable-pi` for UEFI-only networks. The graphical option stages the [Alpine 3.25.1 netboot archives](https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/) for x86_64 and aarch64. The installer checks both SHA-256 digests before extracting the LTS kernels, initramfs files and module images. Budget about 661 MiB for the two installed UEFI sets and several GiB of temporary space during setup. These downloads are boot dependencies. The target OS cache stays empty until you choose an image.

For an existing service, first follow the [binary update instructions](../README.md#operate-and-update) and then run the following command. The helper also works without `--enable-pi`.

```bash
sudo ./deploy/graphical.sh --enable-pi
```

The Pi option on this helper assumes [native Pi netboot](raspberry-pi.md) is already installed. On an older Pi installation, check that `overlays/vc4-kms-v3d-pi5.dtbo` is present under the Pi TFTP directory and add `dtoverlay=vc4-kms-v3d-pi5` once to its `config.txt` for KMS graphics. The fresh installer does this automatically.

Both clients need wired DHCP, DNS and access to Alpine's main and community repositories on each boot. They fetch packages into RAM even if the target OS is cached. Use a trusted, isolated deployment network. The default HTTP boot chain carries privileged code and installation credentials. Keep untrusted devices off this network.

## Use the client

The four steps are **Access**, **Catalog**, **Settings** and **Installation**. The client starts in dark mode. Press **F4** at any step to switch themes for this boot session. On smaller screens the catalog and form use a single column. Scroll through the content above the client log or use Tab to move between controls.

1. Sign in to the server's web console and generate a **Client code**, or prepare a job for one machine and use its installation code.
2. On UEFI, boot over IPv4 and press **G**. Press **I** instead for the original text flow. On a Pi 5 with the graphical option enabled, the firmware loads Alpine directly. Allow time for the packages and display drivers to load.
3. Check the keyboard layout with **F3** before entering credentials. Enter the code. A prepared job skips the catalog and form.
4. Press **/** to search and **F6** to find additional releases. Choose a card and, if it lists multiple versions, select the exact build. **Cached** indicates a local image. **Download** requires an explicit checkbox for that exact version. Opening a card or refreshing the list never starts an OS download. A busy release can be refreshed later.
5. Choose the disk and interface. Enter the host, domain, account and password. Leave all three IPv4 fields blank for DHCP where supported. Proxmox requires a static address and email. The chosen MAC is used by profiles that support interface matching.
6. Review the target. Choose **Edit** or press Esc to correct the settings. Re-enter the password and renew any download approval after editing. Type `ERASE` and confirm preparation to send the request. Local checks leave the setup code intact. A request rejected during server validation consumes it, so generate a fresh code in that case. The server verifies downloaded images before preparing boot files.
7. Check the **physical machine, disk model, size and path**. The final button requires the exact phrase shown, such as `ERASE /dev/vda`. Cancel to leave the disk untouched. An approved download may remain cached.

The client excludes read-only, empty and mounted devices, disks with mounted descendants and active stacked devices. It compares the selected disk's model, size, path, device number, serial and WWN where available before handing over. It also checks the configured MAC when present. Avoid hot-plugging devices. The next kernel may enumerate disks differently. Disconnect unrelated storage before unattended deployment.

## Search the catalog

Press **/** and type a name, version or both. For example, `ubuntu 24.04` narrows the results to matching Ubuntu releases. Search also recognizes short names such as `pbs` and `pve` and architecture aliases such as `x86_64`. Every word must match. Filtering happens in RAM as you type. Your query stays on the client.

- **This machine** is the default. Choose **All architectures**, **x86_64** or **ARM64** to inspect other targets. The client marks incompatible images and blocks installation. The server independently checks the architecture and boot method. A Pi disk image and a generic ARM64 UEFI image are different targets.
- **All images**, **Cached** and **Not cached** filter individual versions before the client groups them. A card for multiple releases shows how many are cached. Open it to see versions in descending order. Selecting a single result opens the form directly.
- **F6** adds entries from [official sources](sources.md#extended-catalog) to the current session, preserving the search and filters. Try it when a release is missing. For example, type `centos` and press F6. The server checks supported publisher indexes and checksums. It does not search arbitrary websites or accept user-supplied download URLs.
- Check the log for unavailable sources. Standard releases, cached media and results from reachable sources remain usable. F5 reloads the active list and hardware. Extended metadata is shared for ten minutes, or one minute after a partial failure. Sign out to return to the standard catalog.

**Only the version you approve can be downloaded.** Checking an index, examining a version, changing a filter or leaving the form never authorizes an image transfer. Older images can be outside the publisher's support period. Check the release before deploying it.

| Key | Action |
| --- | --- |
| F2 | Switch English and French on the access or catalog screen |
| F3 | Switch the local keyboard between US and French |
| F4 | Toggle dark and light mode for this boot session without resetting the form |
| `/` | Focus the search field and select the current query |
| Down or Enter in search | Focus the first result |
| F5 | Refresh the active catalog and hardware list |
| F6 | Look up additional systems and versions from official sources |
| Arrow keys | Move between cards or navigate a selector |
| Tab / Shift+Tab | Move between controls |
| Space / Enter | Toggle a checkbox or activate a focused button |
| Esc | Return from settings or a version list, then clear search, reset filters and finally sign out, one step at a time |

## Progress and handoff

The bottom pane displays timestamped client events, hardware detection, preparation status, transfer counters and errors. It keeps up to 400 lines. It is read-only. The client polls its own job every two seconds and never subscribes to another client's administrative logs. Progress uses actual transfer sizes when available and pulses when the total is unknown.

- **UEFI** loads the same installer kernel, command line and initrd as the iPXE profile using `kexec`. Proxmox requires extra RAM for the prepared ISO inside the initramfs. When the kernel changes, the distribution installer takes over the display. Follow subsequent events in the web console or on the installer screen. Reporting depends on the [profile](compatibility.md).
- **Recovery** applies when direct loading fails before the kernel switch, for example when kexec is blocked. Note the single-use recovery code, reboot the **same machine**, press **I** and enter it within 20 minutes or before job expiry, whichever comes first. This starts the prepared installer directly. Do not enter the code on another target. A failure after a successful kernel switch cannot return to GTK.
- **Raspberry Pi 5** streams the compressed image to the confirmed disk, verifies the compressed stream and applies first-boot settings. Progress measures compressed bytes received. A write failure or checksum mismatch can leave a partial disk. Reinstall before booting from it.

## Troubleshooting

If Xorg cannot start, reboot into **I** on UEFI. The Pi attempts its text client automatically. Inspect `/var/log/pxe-bootstrap.log` in the temporary Alpine environment before powering off. Check repository access, RAM, display drivers, module availability and the graphical boot files under `/srv/pxe-homelab/client/`. Remove the `pi5.enabled` marker to restore text startup on the Pi. Moving the UEFI platform directories out of this location hides **G**.

The automated tests use fake disks and HTTP fixtures. The graphical smoke test stops at final confirmation. Validate each hardware and firmware combination with a disposable target before using it on a live machine.

## Artwork

Brand marks identify the selected system. The respective owners retain their rights. Bundled PNGs come from the [CentOS mark](https://www.centos.org/assets/icons/favicon.svg), [Debian open logo](https://www.debian.org/logos/openlogo-nd.svg), [Ubuntu Circle of Friends](https://assets.ubuntu.com/v1/f38b9c7e-COF%20apple-touch-icon.png), [Rocky Linux](https://rockylinux.org/favicon.png), [Proxmox](https://www.proxmox.com/favicon.svg), [Raspberry Pi](https://www.raspberrypi.com/favicon.ico) and the [Arch Linux](https://archlinux.org/art/) `filesystem` package's `/usr/share/pixmaps/archlinux-logo.svg`. SVG sources were rasterized for the client. Proxmox VE and Backup Server share the Proxmox mark. Ubuntu editions use the Ubuntu mark. Raspberry Pi OS editions share the Raspberry Pi mark.
