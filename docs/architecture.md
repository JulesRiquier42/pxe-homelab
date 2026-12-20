# Architecture and security

## Boot paths

The Go service embeds the web console, iPXE scripts, installation templates and native Pi client. It uses the Go standard library and calls system tools for ISO preparation and password hashing.

- **UEFI clients** receive their IPv4 lease from the existing DHCP service. The optional dnsmasq proxy provides boot information on the selected interface and serves the architecture-specific iPXE binary over TFTP. The iPXE startup script opens the HTTP menu. A client code opens the catalog. A prepared installation code opens the selected job.
- **Raspberry Pi 5** uses its EEPROM bootloader and built-in Ethernet controller to load Alpine from TFTP. An OpenRC overlay launches a Python console. The Pi requests a job, streams a compressed disk image from the server and applies the first-boot settings. See [Raspberry Pi setup](raspberry-pi.md).
- **[Graphical clients](graphical-client.md)** use a platform-specific Alpine overlay containing the GTK program and artwork. The overlay contains no job credentials. After authorization the client polls its own job and uses kexec on UEFI or the native writer on Pi. The client exposes no network service.
- **Administrators** sign in through the browser to manage media, authorize clients and follow events. The boot menus run on the client before an operating system is installed.

## Download policy

Catalog refresh and image transfer are separate operations. On startup, every six hours and on manual refresh, the service reads upstream indexes and checksum lists. Previously known releases remain available when a source fails. A refresh never schedules an OS image download.

Alpine packages for the diskless clients are separate from OS images. `GET /alpine/…` stores them on first use. It accepts only index and package files from the main and community repositories of the Alpine version in use.

| Request | Effect |
| --- | --- |
| `GET /api/state`, `POST /boot/open`, `POST /pi/open`, `POST /client/{platform}/open` | Read available releases or open an existing job. No image transfer starts. |
| `POST /api/refresh` | Refresh release metadata. |
| `POST /api/fetch` | An authenticated administrator requests one image by ID. The console sends its displayed checksum so the server can reject a stale selection. |
| `POST /api/import` | Store an administrator-supplied ISO locally. |
| `POST /api/jobs` | Prepare a job from local media. A missing file fails the request. |
| `POST /boot/submit`, `POST /pi/plan`, `POST /client/{platform}/plan` | Validate a client code and plan. A remote image requires an explicit `download_sha256` matching that release. A missing or mismatched approval cannot authorize a download. |

On a graphical setup-code request, `browse: true` includes cross-platform metadata for inspection. With `extended: true`, the server also requests a bounded set of publisher indexes and checksums, then rechecks the code. Concurrent lookups share a single refresh. The in-memory extended catalog is independent of `catalog.json`. Downloaded images join the regular cache. Search text stays on the client. The plan endpoint always enforces the requesting platform and never accepts an arbitrary image URL.

The checksum binds the choice to the selected image. The one-time code authorizes the client. A holder of a client code can request a supported image and start a deployment, so share codes only with trusted operators.

Approved transfers use a temporary `.part` file. The server verifies the SHA-256 digest before renaming it. It prepares the boot assets and marks the image ready. Concurrent preparations of the same ID share the work. A failed transfer stops the job. The operator must explicitly request a retry. The server never upgrades a cached image on a schedule.

A client reading local media over the LAN still transfers bytes from the server. OS installers may contact external package repositories. The [compatibility matrix](compatibility.md) lists the main dependencies.

## Storage and lifetimes

The systemd deployment uses `/var/lib/pxe-homelab` for service data. Restrict backups to trusted operators.

| Path or resource | Contents and lifetime |
| --- | --- |
| `admin.json` | Salt and derived administrator password. Persists across restarts. |
| `bootstrap-password` | Initial login secret. Removed on a successful password change. |
| `alpine/` | Packages fetched by the graphical and Pi clients, at most 2 GiB. Superseded packages are removed when the Alpine index changes. |
| `catalog.json` | Cached release metadata. |
| `media/<release-id>/` | ISO or compressed image, manifest, extracted files and a `.ready` marker after preparation. Retained until removed by the operator. |
| `jobs/<job-id>/` | Per-job files, including large Proxmox copies. The running service cleans up expired jobs. |
| `/srv/pxe-homelab/tftp/` | Bootloaders, iPXE startup script and optional Pi boot files. |
| `/srv/pxe-homelab/client/` | Graphical UEFI assets and optional Pi graphical startup marker. |
| `/srv/pxe-homelab/pi/` | Optional Pi kernel module image served over HTTP. |
| In memory | Sessions last eight hours, client codes 20 minutes, prepared codes two hours and jobs six hours. Restarting clears these and the web log. |

The service can leave job directories behind if stopped before cleanup. Stop the service and verify no clients need the files before removing abandoned copies. Preserve the media directory when upgrading to reuse downloaded images.

## Network and access control

Use an isolated deployment LAN. Keep the web port, DHCP proxy, PXE discovery and TFTP traffic on that network. The bundled dnsmasq configuration disables DNS and contains no address pool. The existing DHCP service must remain active.

- Browser sessions use HttpOnly, SameSite Strict cookies. HTTPS deployments also set the Secure attribute. State-changing console requests require the `X-PXE-Request` header. Login and client-code attempts are rate limited by source address.
- Administrator passwords use PBKDF2-HMAC-SHA256 with a random salt and 600,000 iterations. A password set before this version keeps 310,000 until it is changed. OpenSSL hashes the target password before the job is stored in memory.
- Boot files and prepared distribution media are accessible without a web login. Installation answers and job-specific resources use random 128-bit URL tokens. Protect these URLs because the responses can contain password hashes.
- HTTP exposes data in transit, including credentials entered in boot forms. DHCP and TFTP also lack encryption. Keep untrusted devices off the deployment network.

## TLS

The executable accepts `-tls-cert` and `-tls-key` together. Use a systemd override for `ExecStart`, grant the service account read access to the certificate and private key, and set `PXE_BASE_URL` to the HTTPS origin. Update the iPXE and Pi boot URLs together. Verify certificate trust on every boot environment and installer before switching. TLS protects the web traffic only.

## Progress reporting

The console subscribes to server-sent events and keeps up to 500 recent events. The service also writes to journald. While a transfer is active, the boot clients poll for the amount downloaded on the server.

Debian and Ubuntu helpers report recognized installer stages. Raw installer logs stay on the client because they may contain credentials. Other profiles report fewer stages or use the local console. A final-stage event records that the installer reached its hook. Verify the first boot separately.
