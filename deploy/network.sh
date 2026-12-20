#!/usr/bin/env bash
# Resolve the local interface without saving host-specific values in this repo.
# Inputs are the output of "ip -o -4 route show default" and "ip -o -4 addr show scope global".
resolve_pxe_network() {
  local routes=$1 addresses=$2 chosen=${PXE_INTERFACE:-} requested=${PXE_SERVER_IP:-}
  local -a interfaces candidates
  if [[ -z "$chosen" && -z "$requested" ]]; then
    mapfile -t interfaces < <(awk '{for (i=1; i<NF; i++) if ($i=="dev") print $(i+1)}' <<< "$routes" | sort -u)
    if (( ${#interfaces[@]} != 1 )); then
      echo "Set PXE_INTERFACE or PXE_SERVER_IP to select the deployment network." >&2
      return 1
    fi
    chosen=${interfaces[0]}
  fi
  mapfile -t candidates < <(awk -v dev="$chosen" -v ip="$requested" '
    $3=="inet" {
      sub(/@.*/, "", $2)
      split($4, a, "/")
      if ((dev=="" || dev==$2) && (ip=="" || ip==a[1])) print $2, a[1], a[2]
    }' <<< "$addresses")
  if (( ${#candidates[@]} != 1 )); then
    echo "Select exactly one local IPv4 address with PXE_SERVER_IP and PXE_INTERFACE." >&2
    return 1
  fi
  local prefix octet bits byte
  local -a octets
  read -r iface ip prefix <<< "${candidates[0]}"
  [[ "$iface" =~ ^[a-zA-Z0-9_.:-]+$ && "$prefix" =~ ^[0-9]+$ && $prefix -le 32 ]] || return 1
  IFS=. read -r -a octets <<< "$ip"
  (( ${#octets[@]} == 4 )) || return 1
  network=''
  mask=''
  for octet in "${octets[@]}"; do
    [[ "$octet" =~ ^[0-9]+$ && $octet -le 255 ]] || return 1
    bits=$((prefix > 8 ? 8 : prefix))
    byte=$(( (255 << (8 - bits)) & 255 ))
    mask="${mask:+$mask.}$byte"
    network="${network:+$network.}$((octet & byte))"
    prefix=$((prefix - bits))
  done
  network=${PXE_NETWORK:-$network}
  mask=${PXE_NETMASK:-$mask}
  [[ "$network" =~ ^[0-9.]+$ && "$mask" =~ ^[0-9.]+$ ]]
}
