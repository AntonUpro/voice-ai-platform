#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
dir=local-models/.cache/sip
umask 077
if [ "${1:-}" = up ]; then
    host=${2:-$(ip -4 route get 192.0.2.1 | awk '{for(i=1;i<=NF;i++) if($i=="src") print $(i+1)}')}
    python3 - "$host" <<'PY'
import ipaddress, sys
ip = ipaddress.IPv4Address(sys.argv[1])
if not any(ip in ipaddress.ip_network(net) for net in ("192.168.0.0/16","10.0.0.0/8","172.16.0.0/12")):
    sys.exit("Specify a private LAN IPv4 address")
PY
    for port in 18089 18091; do
        curl --fail --silent --show-error --retry 30 --retry-all-errors --retry-delay 2 \
            --max-time 5 "http://127.0.0.1:$port/health" >/dev/null
    done
    mkdir -p "$dir/config"
    if [ ! -s "$dir/config/password.conf" ]; then
        python3 -c 'import secrets; print("password="+secrets.token_hex(16))' > "$dir/config/password.conf"
    fi
    printf 'external_signaling_address=%s\nexternal_media_address=%s\n' "$host" "$host" > "$dir/config/address.conf"
    printf 'media_address=%s\n' "$host" > "$dir/config/media.conf"
    printf 'SIP_HOST=%s\nSIP_UID=%s\nSIP_GID=%s\n' "$host" "$(id -u)" "$(id -g)" > "$dir/settings"
    CGO_ENABLED=0 GOOS=linux go build -o "$dir/dialer.new" ./services/voice-gateway/cmd/dialer
    chmod 755 "$dir/dialer.new"
    mv "$dir/dialer.new" "$dir/dialer"
    set -- up --build --force-recreate --wait
fi
unset SIP_HOST SIP_UID SIP_GID
exec docker compose --env-file "$dir/settings" -f local-models/dialer/compose.yaml "$@"
