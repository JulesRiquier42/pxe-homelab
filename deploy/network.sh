#!/usr/bin/env bash
# Resolve the local interface without saving host-specific values in this repo.
# Inputs are the output of "ip -o -4 route show default" and "ip -o -4 addr show scope global".
resolve_pxe_network() {
  local routes=$1 addresses=$2 chosen=${PXE_INTERFACE:-} requested=${PXE_SERVER_IP:-}
  local -a interfaces candidates
  if [[ -z "$chosen" && -z "$requested" ]]; then
    mapfile -t interfaces < <(awk '{for (i=1; i<NF; i++) if ($i=="dev") print $(i+1)}' <<< "$routes" | sort -u)
    if (( ${#interfaces[@]} != 1 )); then
      echo "Plusieurs routes ou aucune route par défaut. Préciser PXE_INTERFACE ou PXE_SERVER_IP (voir ip -br -4 addr)." >&2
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
    echo "Sélectionner une seule IPv4 locale avec PXE_SERVER_IP et PXE_INTERFACE (voir ip -br -4 addr)." >&2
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

# ss can include an interface suffix on a wildcard listener (e.g. 0.0.0.0%virbr0).
check_pxe_ports() {
  local iface=$1 ip=$2 port=$3 proxy=$4 protocol ports sockets conflict
  for protocol in tcp udp; do
    case "$protocol" in
      tcp) ports="sport = :$port" ;;
      udp) (( proxy )) || continue; ports='sport = :67 or sport = :69 or sport = :4011' ;;
    esac
    sockets=$(ss -H -ln -A "$protocol" "$ports") || return 1
    conflict=$(awk -v ip="$ip" -v dev="$iface" '
      {
        host = $4
        sub(/:[0-9]+$/, "", host)
        split(host, a, "%")
        if ((a[2]=="" || a[2]==dev) && (a[1]==ip || a[1]=="*" || a[1]=="0.0.0.0")) print $4
      }' <<< "$sockets")
    if [[ -n $conflict ]]; then
      echo "Port $protocol déjà utilisé : $conflict" >&2
      if [[ $protocol == tcp ]]; then
        echo "Choisir un autre PXE_PORT." >&2
      else
        echo "Vérifier le service DHCP/TFTP existant avant d’activer le proxy." >&2
      fi
      return 1
    fi
  done
}
