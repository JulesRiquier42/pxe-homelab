#!/usr/bin/env bash
set -euo pipefail
source deploy/network.sh
unset PXE_INTERFACE PXE_SERVER_IP PXE_NETMASK PXE_NETWORK
routes='default via 192.0.2.1 dev eth0 proto dhcp'
addresses=$'2: eth0 inet 192.0.2.130/25 brd 192.0.2.255 scope global eth0\n3: eth1 inet 198.51.100.4/24 scope global eth1'
resolve_pxe_network "$routes" "$addresses"
[[ $iface == eth0 && $ip == 192.0.2.130 && $network == 192.0.2.128 && $mask == 255.255.255.128 ]]
if resolve_pxe_network "$routes"$'\ndefault dev eth1' "$addresses" 2>/dev/null; then exit 1; fi
if resolve_pxe_network "$routes" "$addresses"$'\n2: eth0 inet 192.0.2.131/25 scope global eth0' 2>/dev/null; then exit 1; fi
PXE_SERVER_IP=198.51.100.4
resolve_pxe_network "" "$addresses"
[[ $iface == eth1 && $ip == 198.51.100.4 && $network == 198.51.100.0 && $mask == 255.255.255.0 ]]
PXE_INTERFACE=eth0
if resolve_pxe_network "$routes" "$addresses" 2>/dev/null; then exit 1; fi

unset PXE_INTERFACE PXE_SERVER_IP
resolve_pxe_network "$routes" '2: eth0@if37 inet 192.0.2.13/24 scope global eth0'
[[ $iface == eth0 && $ip == 192.0.2.13 && $network == 192.0.2.0 ]]

ss() {
  case "$*" in
    *tcp*) echo "$tcp" ;;
    *udp*) echo "$udp" ;;
    *) return 1 ;;
  esac
}
tcp="LISTEN 0 128 127.0.0.1:8080 0.0.0.0:*"
udp="UNCONN 0 0 0.0.0.0%virbr0:67 0.0.0.0:*"
check_pxe_ports eth0 192.0.2.13 8080 1
udp="UNCONN 0 0 0.0.0.0%eth0:67 0.0.0.0:*"
check_pxe_ports eth0 192.0.2.13 8080 0
if check_pxe_ports eth0 192.0.2.13 8080 1 2>/dev/null; then exit 1; fi
for listener in 0.0.0.0 192.0.2.13 '*'; do
  tcp="LISTEN 0 128 $listener:8080 0.0.0.0:*"
  if check_pxe_ports eth0 192.0.2.13 8080 0 2>/dev/null; then exit 1; fi
done
