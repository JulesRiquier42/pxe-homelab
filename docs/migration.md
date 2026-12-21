# Move the PXE server to a VM or LXC

A Debian VM with systemd and a bridged network adapter is a straightforward choice for the full proxy. Give the guest a stable IPv4 address on the same VLAN as the clients. A NAT-only adapter does not receive their DHCP broadcasts. Install inside the guest, keeping the hypervisor separate.

For LXC, use a guest with systemd and a bridged interface. Check that the container can start the hardened service and that its network policy permits dnsmasq to bind DHCP and TFTP sockets. If the proxy fails, inspect the journal. You can run HTTP alone with an external boot service or use a VM. There is no need to make the container privileged by default.

Allow traffic only on the trusted deployment LAN. Check the guest and hypervisor firewalls for the configured HTTP port (TCP 8080 by default), proxy DHCP (UDP 67), TFTP (UDP 69 and the negotiated transfer ports) and PXE discovery (UDP 4011). The installer checks local listeners only. Keep the existing address-assigning DHCP server in place. Reserve enough space for the [persistent data](architecture.md#storage-and-lifetimes) and temporary copies.

## Build and transfer the bundle

On the build machine, run `make bundle` from the checkout with Go 1.24 or newer, Make and GNU tar. Copy `bin/pxe-homelab-linux.tar.gz` and its `.sha256` file over a trusted connection to an empty directory on the guest. The archive includes static Linux amd64 and arm64 binaries, scripts, units and documentation. No credentials or media are included.

On the guest, run the following commands. Omit `sudo` if already root.

```bash
sha256sum -c pxe-homelab-linux.tar.gz.sha256
tar -xzf pxe-homelab-linux.tar.gz
cd pxe-homelab
./deploy/install.sh --dry-run --enable-proxy --enable-gui
```

For a new server, continue with the [normal installation](../README.md#install-the-server). The guest still needs runtime packages and Internet access for the selected boot archives and catalog.

## Migrate an existing server

1. Give the new guest its own address. Select the same options as on the old server. Add `--enable-pi` if needed. Use `--no-start` to keep both new units inactive.

   ```bash
   sudo ./deploy/install.sh --install-deps --enable-proxy --enable-gui --no-start
   ```

2. Finish all current jobs, stop new deployments and back up the old data. On the **old server**, disable the old proxy so it stays off across a reboot. Omit the proxy unit throughout for HTTP-only installations.

   ```bash
   sudo systemctl disable --now pxe-homelab-proxy.service pxe-homelab.service
   ```

3. Transfer `admin.json`, `media/`, and, if present, `catalog.json` and `bootstrap-password` from the old `/var/lib/pxe-homelab/` into the same directory on the new guest. Use a private, authenticated transfer and preserve file modes. Skip `jobs/`. The installer already regenerated the network configuration and boot files in `/etc/pxe-homelab/` and `/srv/pxe-homelab/` for the new IP. Review custom overrides separately.
4. On the **new guest**, fix ownership inside the guest, check the HTTP menu and then enable the proxy.

   ```bash
   sudo chown -R pxehomelab:pxehomelab /var/lib/pxe-homelab
   sudo chmod 0700 /var/lib/pxe-homelab
   sudo systemctl enable --now pxe-homelab.service
   # Use the URL printed during setup, replacing the example below.
   curl --noproxy '*' -fsS 'http://192.0.2.20:8080/boot/menu?arch=amd64'
   ```

   Look for `#!ipxe` on the first line. Sign in with the previous password and check the cached images. Once those checks pass, run `sudo systemctl enable --now pxe-homelab-proxy.service`. Update any external boot URLs and the [Pi EEPROM](raspberry-pi.md#configure-the-eeprom) if the IP changed. Generate fresh codes.
5. Boot a test client up to the menu and exit without submitting a job. Check `sudo journalctl -u pxe-homelab-proxy -b` if it does not appear. For rollback, disable and stop the new services before re-enabling the old ones, then restore the previous boot addresses.

## Update from a bundle

Build, verify and unpack the new archive in a fresh directory. Back up the data and finish all jobs. From the extracted `pxe-homelab` directory on x86-64, run the following commands. Use `bin/linux-arm64/pxe-homelab` instead on ARM64.

```bash
sudo systemctl stop pxe-homelab
sudo install -m 0755 bin/linux-amd64/pxe-homelab /usr/local/bin/pxe-homelab
sudo systemctl start pxe-homelab
```

Review unit and boot file changes separately. The initial installer refuses to overwrite an installed unit.
