#!/bin/sh
set -eu
cd "$(dirname "$0")"
file=../.cache/pilot/settings
if [ ! -f "$file" ]; then
 (umask 077; python3 -c 'import secrets
for key in ("PILOT_TOKEN","PILOT_DB_PASSWORD"):
    print(key+"="+secrets.token_hex(32))' > "$file")
fi
if ! grep -q '^PILOT_APP_PASSWORD=' "$file"; then
    python3 -c 'import secrets; print("PILOT_APP_PASSWORD="+secrets.token_hex(32))' >> "$file"
fi
exec docker compose --env-file "$file" -f compose.yaml "$@"
