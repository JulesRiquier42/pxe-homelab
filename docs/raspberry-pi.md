# Raspberry Pi 5 network installation

This path uses the native EEPROM bootloader, built-in Ethernet and a temporary Alpine Linux environment. It supports the Raspberry Pi OS Lite and Ubuntu Server for Pi disk images in the catalog. Press **F6** in the [graphical catalog](graphical-client.md#search-the-catalog) for Raspberry Pi OS Desktop and additional releases. Generic arm64 UEFI ISOs use a separate boot path.

## Prepare the server

Follow the [Arch Linux installation guide](../README.md#install-the-server) with `--enable-proxy --enable-pi`. The installer verifies the Alpine archive and places boot files under `/srv/pxe-homelab/tftp/pi5/`. Alpine retrieves its kernel modules and configuration overlay from the PXE server and installs runtime packages from its repositories, through the server's package cache when available. The Pi needs Internet access for that step even when its target image is cached.

Add `--enable-gui` at installation for the [graphical client](graphical-client.md). The Pi then starts GTK directly and falls back to the text console if graphics fail. The numbered prompts below describe text mode.

## Configure the EEPROM

Start from a working Raspberry Pi OS installation. Record your existing settings and keep a recovery card available. Check the [official bootloader configuration guide](https://www.raspberrypi.com/documentation/computers/raspberry-pi.html#raspberry-pi-bootloader-configuration) before changing boot order.

```bash
sudo rpi-eeprom-config -e
```

Update the following entries, preserving other settings. Replace the documentation address `192.0.2.20` with the server's actual IPv4 address. Keep the trailing slash on the prefix.

```text
BOOT_ORDER=0xf12
TFTP_IP=192.0.2.20
TFTP_PREFIX=1
TFTP_PREFIX_STR=pi5/
```

This example tries the network first, then the SD card, and repeats. Save the settings and follow the EEPROM tool's instructions to apply them. After installation, restore a boot order that prefers the installed storage. For example, `0xf461` tries SD, NVMe and USB in that order before restarting the sequence.

## Select and install an image

1. Connect Ethernet, a display and a keyboard. In the web console, generate a **Client code** (`Code client`).
2. Boot the Pi from the network. Select `1` for French (default) or `2` for English, then enter the code. The local console lists compatible images and their cache status. Type `R` to reload the server list, or press Enter with a blank selection to cancel.
3. Enter an image number. A cached image proceeds directly to configuration. For a remote image, type `yes` in English or `oui` in French to authorize the download. Pressing Enter declines and returns to the list.
4. Choose an unmounted disk by number or exact path, check the displayed device name and enter the host, user and network settings. An empty disk selection cancels the installation. Type `ERASE` to submit the plan. Only then can the server download the selected image. Watch the transfer progress on the client.
5. Check the disk path again. The Pi refuses missing or mounted disks. Type `ERASE` followed by a space and the exact device path shown on screen to begin writing.
6. Wait for verification and configuration to finish. Power off, select the installed disk in the boot order, then start the Pi.

A prepared installation code skips the catalog and configuration form. The final disk confirmation still applies.

> The Pi verifies the compressed stream after writing. A failed checksum or interrupted write leaves the target unsafe to boot. Repeat the installation on a known-good disk.

Raspberry Pi OS uses `userconf.txt`, an SSH marker and an optional NetworkManager profile for static IPv4. Ubuntu uses cloud-init files on the boot partition. Verify access, networking and the boot order on the actual device.
