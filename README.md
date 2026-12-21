# PXE Homelab

PXE Homelab serves Linux and Proxmox installers over IPv4 from an Arch Linux, Debian or Ubuntu server. Pick an operating system at the client during network boot, or prepare a deployment in the authenticated web console. The optional dnsmasq proxy supplies boot information while your existing DHCP server continues to assign addresses.

**You decide which images to download.** The server checks official release indexes and checksums at startup and every six hours. Opening or refreshing the catalog transfers metadata only. You can ignore a new release and continue to install your cached version.

[Install the server](#install-the-server) · [VM and LXC migration](docs/migration.md) · [Graphical client](docs/graphical-client.md) · [Supported systems](docs/compatibility.md) · [Raspberry Pi 5](docs/raspberry-pi.md) · [Architecture and security](docs/architecture.md) · [Sources](docs/sources.md) · [Changelog](CHANGELOG.md)

## Choose an installation workflow

| Where you choose the OS | How it works |
| --- | --- |
| On the [graphical client](docs/graphical-client.md) | Boot a temporary Alpine desktop with **G** on UEFI or automatically on an enabled Pi 5. Press `/` to search, then `F6` for more OS families and versions. Filter by architecture or cache status. |
| At a UEFI client | Generate a **Client code** in the console. Boot over IPv4, enter the code and browse compatible cached and remote images. Approve a download only if needed. |
| At a Raspberry Pi 5 | Use the same type of client code in the [native Pi console](docs/raspberry-pi.md). Choose a compatible compressed disk image. |
| In the browser | Download a specific release or import a supported ISO. Select a local image, configure the target and enter the resulting installation code at the client. |

The web console, graphical client, iPXE menus and native Pi prompts support English and French. Each environment has its own language selection. Interface preferences do not change the installed system’s [locale or keyboard layout](docs/compatibility.md#before-deploying).

## Monitoring

Overview puts failed installations first, followed by started jobs and preparations. Open **Installations** for all jobs, including those ready to boot. A final-stage report still requires checking the first boot. The **Errors only** filter applies to log severity. A failed job can also produce informational messages. Source warnings refer to the catalog and are listed separately.

The console keeps the last snapshot on screen if the connection drops. A banner indicates stale data or an interrupted log stream. Choose **Retry** to request a fresh snapshot. In **Log**, combine a severity filter with a search in the displayed language.

On tablets and phones the five sections move to the bottom of the screen. Open **Settings** to find keyboard help and sign out.

## Language, theme and keyboard

Choose **FR** or **EN** on the sign-in screen or in the console header. Use the moon or sun button to switch between dark and light mode. The console starts in French and follows the operating system theme until you choose a theme. Preferences are saved in the current browser when local storage is available.

| Web console keys | Action |
| --- | --- |
| `Tab` / `Shift+Tab` | Move forward or backward through controls. |
| Arrow keys, `Home`, `End` | Move between navigation items or image rows, or jump to the first or last item. |
| `Enter` / `Space` | Activate a focused button. A download prompt starts with Cancel selected. |
| `1` through `5` | Open Overview, System images, Installations, Log or Settings, in that order. |
| `/` | Open the image search. Use the down arrow or Enter to focus the first match. |
| `M` | Return focus to the current section in the sidebar. |
| `Esc` | Close a dialog or clear search. Press again in an empty search field to focus the sidebar. |
| `?` | Show keyboard help. Open the same guide in Settings or from the desktop sidebar to disable single-key shortcuts. |

Typing in a field or working in a dialog suspends global shortcuts. Closing a dialog restores focus to the control that opened it when available. Live updates preserve the search field and the password form.

### At the boot client

- **Graphical mode** uses F2 for language at sign-in or in the catalog, F3 for keyboard layout, F4 for theme, `/` to search, F5 to refresh, F6 to extend the catalog, arrows to browse, Tab to move and Space or Enter to activate controls. [Setup and recovery](docs/graphical-client.md).

- **iPXE** starts in English. Use `L` on the main menu to switch languages and `I` to enter a code. Navigate with the arrows and Enter, use `1` through `9` for the first nine choices, and press `R` to reload the catalog. Escape returns from the settings form to the image list. The menu requests a dark background with a cyan selection where the firmware supports color commands. French labels use ASCII for firmware compatibility.
- **Raspberry Pi 5** offers `1` for French or `2` for English at startup. Select images and available disks by number. Check the full device path before confirming. See [the Pi guide](docs/raspberry-pi.md).

> **Data loss warning**
>
> Automated installations overwrite the selected **client disk**. Back up the target, verify its device path and test with a disposable disk or VM first. A prepared installation code can start an unattended installation as soon as the client accepts it.

## Requirements

- An Arch Linux, Debian or Ubuntu server with Bash, systemd, a stable IPv4 address and enough disk space for images, extracted files and temporary installer copies.
- A trusted wired deployment network with DHCP. Use the bundled proxy on the same broadcast domain as the clients. Check for existing PXE, proxy DHCP or TFTP services before enabling it.
- A supported amd64 or arm64 UEFI client with IPv4 network boot, or a Raspberry Pi 5 with Ethernet. The supplied iPXE binaries require a firmware configuration that permits them to run. The project does not provision Secure Boot trust.
- Internet access for the server to discover and download releases. Some installers also retrieve packages from upstream repositories. See [network dependencies](docs/compatibility.md).

The web service uses HTTP by default. The optional proxy also serves TFTP. Restrict access to a trusted LAN or deployment VLAN. Never forward the service to the public Internet. See [security considerations](docs/architecture.md#network-and-access-control).

## Install the server

From a clean checkout or an [unpacked Linux bundle](docs/migration.md#build-and-transfer-the-bundle), preview the configuration as a regular user. Check the detected LAN before running the second command. This example enables UEFI network boot and the graphical client.

```bash
./deploy/install.sh --dry-run --enable-proxy --enable-gui
sudo ./deploy/install.sh --install-deps --enable-proxy --enable-gui
```

The preview lists missing packages and checks local ports without downloading files or changing the host. A minimal system needs `iproute2` for the network preview. Check separately for other PXE responders on the LAN. The installer leaves firewall rules and the existing DHCP server alone.

| Option | Effect |
| --- | --- |
| `--install-deps` | Install missing packages with pacman on Arch or apt-get on Debian and Ubuntu. Omit to manage packages yourself. |
| `--enable-proxy` | Serve iPXE via TFTP and supply proxy DHCP. Without this option, provide your own boot infrastructure and chain to `/boot/menu?arch=${buildarch}` on the configured origin. |
| `--enable-gui` | Add the [graphical client](docs/graphical-client.md). Omit for text mode. |
| `--enable-pi` | Add the [Raspberry Pi 5](docs/raspberry-pi.md) boot files. Requires `--enable-proxy`. |
| `--no-start` | Install files without enabling or starting units. Use this to [migrate an existing server](docs/migration.md). |

Run `sudo ./deploy/install.sh --install-deps` for HTTP alone. The installer reuses `bin/pxe-homelab` from `make build` if present in a checkout. Otherwise it builds from source in a temporary directory, installing the distribution's Go package if needed with `--install-deps`. The module needs Go 1.24 or newer. [Go toolchain selection](https://go.dev/doc/toolchain) may download a newer compiler. For older distributions or a small guest, use the bundle to skip Go and Make entirely on the server.

The installer creates a dedicated service account and systemd units. On Debian and Ubuntu the proxy uses `dnsmasq-base` to avoid installing a separate system service. Boot files for the selected options are downloaded and checked against pinned SHA-256 digests. The OS image cache starts empty. On a normal start the installer checks the HTTP boot menu before starting the optional proxy.

### Choose the network if needed

The default is the single IPv4 address of the default route interface on TCP port 8080. With multiple networks, addresses or a VPN, run `ip -br -4 addr show` and select the address reachable by clients. Ambiguous selections stop installation. The subnet and mask are calculated automatically.

```bash
# Replace the example address with the server's own LAN address.
sudo env PXE_SERVER_IP=192.0.2.20 ./deploy/install.sh --install-deps --enable-proxy --enable-gui
```

Use `PXE_INTERFACE` to select an interface, `PXE_PORT` to change the HTTP port, and `PXE_NETWORK` and `PXE_NETMASK` to override the subnet address and dotted mask. Pass the same values to the preview and installation. The service runs unprivileged, so choose a port between 1024 and 65535 that the service account can bind.

### Sign in

Open the URL printed by the installer, for example `http://192.0.2.20:8080` with the example values above. Read the initial password on the server.

```bash
sudo cat /var/lib/pxe-homelab/bootstrap-password
```

Change it under **Settings** (`Paramètres`). Changing the password removes the bootstrap file and ends existing sessions. Sign in again with the new password.

## Install from the client catalog

With `--enable-gui`, choose **G** on UEFI or start the graphical Pi client. [Search the catalog](docs/graphical-client.md#search-the-catalog) by name and version. Press **F6** for CentOS Stream, Ubuntu Desktop, Raspberry Pi OS Desktop and additional releases of existing families. Browsing other architectures is read-only on an incompatible machine. The following steps describe text mode.

1. In the console, select **Client code** (`Code client`). This code is valid for 20 minutes. You can generate it with an empty image cache.
2. On the target, start IPv4 network boot. In iPXE, choose **Browse the OS catalog or start a prepared installation** and enter the code. For a Pi, use the [native boot guide](docs/raspberry-pi.md).
3. Pick an OS and version. **Cached** uses the local image. **Download required** opens a confirmation menu. **Back to the OS list** is the default. Choose **Download this image when I submit the installation** to authorize only that image. You can return to the list without starting a transfer.
4. Enter the hostname, domain, user, password, disk and network settings. Use `-` for unused iPXE fields. Check the disk path carefully before typing `ERASE` and submitting.
5. The server validates the form, downloads the approved image if needed, verifies its SHA-256 checksum and prepares the installer. The client polls for progress and boots the installer when ready. A failed transfer or checksum stops the job.
6. Monitor the client and the **Log** (`Journal`). After installation, boot from the target disk.

**Reload the server catalog** reopens the current server list using the same client code. Use it while a catalog refresh or another transfer is in progress. A submitted form consumes the code, including on validation failure.

## Prepare an installation in the browser

1. Open **System images** (`Images système`). **Refresh** (`Actualiser`) checks for releases without downloading them.
2. For a remote entry, select **Download** (`Télécharger`), review the version and architecture, and confirm or cancel. Alternatively, use **Import ISO** (`Importer un ISO`) for a [supported local file](docs/compatibility.md#imported-isos).
3. Choose **Configure** (`Configurer`) on a local image. The **New installation** form lists local files only. If a file is missing, download or import it explicitly.
4. Complete the form, check the selected disk and type `ERASE`. Generate the installation code. It is valid for two hours and tied to the selected deployment.
5. Enter the code on a compatible network-booted client. The selected installation proceeds without a second OS selection.

For DHCP, leave the static network fields empty in the browser. For static IPv4, supply an address with prefix length, gateway and DNS server. Ubuntu Server on UEFI also requires the network adapter's MAC address for static configuration. Proxmox requires a static address and email address.

## Operate and update

Check the installed units and follow their logs. Skip the proxy commands on web-only deployments.

```bash
sudo systemctl status pxe-homelab pxe-homelab-proxy
sudo journalctl -u pxe-homelab -f
sudo journalctl -u pxe-homelab-proxy -f
```

The service reads `/etc/pxe-homelab/service.env`. The proxy reads `/etc/pxe-homelab/dnsmasq.conf`. If the address or port changes, also update the URLs in `/srv/pxe-homelab/tftp/autoexec.ipxe` and, when enabled, `/srv/pxe-homelab/tftp/pi5/cmdline.txt`. Update the Pi EEPROM server address if necessary and restart the affected services.

For an installation from a bundle, follow the [bundle update instructions](docs/migration.md#update-from-a-bundle). For a source checkout, wait for all active installations to finish and back up the [persistent data](docs/architecture.md#storage-and-lifetimes). Review changes before installing.

```bash
git pull --ff-only
make test build
sudo systemctl stop pxe-homelab
sudo install -m 0755 bin/pxe-homelab /usr/local/bin/pxe-homelab
sudo systemctl start pxe-homelab
```

The binary includes the web UI, iPXE scripts, graphical client and Pi console. Restarting invalidates active codes and jobs. Review changes to systemd units and external boot files separately. The initial installer refuses to overwrite an existing unit.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| No network boot | Check wired connectivity, IPv4 UEFI boot, firmware trust settings, DHCP lease, subnet, firewall and proxy logs. |
| iPXE repeats or never opens the menu | Check TFTP access to `autoexec.ipxe` and HTTP access to the configured boot URL. |
| Only some releases appear | Check architecture and boot method, then source warnings. Reload the server catalog after metadata refresh. |
| An image appears in the catalog but not in the web installation form | Download it explicitly, import it, or use a client code to choose it at boot. |
| Download or preparation failed | Read the live log. Check free space, mirror access, checksums and required extraction tools before retrying. |
| Pi cannot load boot files | Check the [EEPROM settings](docs/raspberry-pi.md) and TFTP directory prefix. |

## Development

Use loopback for local testing. The initial password is written to `data/bootstrap-password`.

```bash
make test build
./bin/pxe-homelab -listen 127.0.0.1:8080 -base-url http://127.0.0.1:8080 -data ./data
```

Run `go test -race ./...` for the server tests, `python3 -B -m unittest discover -s tests` for the Pi prompts and `node --test tests/interface.test.js` for browser preferences, translations, monitoring, image actions and log filters. Set `PXE_LIVE_TEST=1` to include a check against the official metadata sources. That check requires Internet access and does not download OS images. The automated tests do not perform a full installation on physical hardware.

### Interface checks

- With GTK 3, PyGObject and Xvfb, run `xvfb-run -a python3 -B tests/gtk_smoke.py`. The test uses simulated devices and stops before writing to disk.
- With Playwright and its Chromium browser installed in the test environment, run `node tests/web_smoke.cjs /tmp/pxe-screens`. Omit the output directory to skip screenshots. The script builds a private instance on loopback with temporary storage. Startup checks official catalog metadata. The test visits sign-in, all five sections and two dialogs in both themes at 320, 390, 800, 1024 and 1440 pixels. It also checks keyboard controls and language changes. No image download or installation is requested.
