#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
umask 077
file="${GENESIS_INDEX_ENV:-${XDG_CONFIG_HOME:-$HOME/.config}/genesis/indexes.env}"
mkdir -p "$(dirname "$file")"
if [ ! -e "$file" ]; then
  (
    set -C
    for name in PG_PASSWORD NEO_PASSWORD EMBED_TOKEN; do
      printf 'GENESIS_%s=%s\n' "$name" "$(openssl rand -hex 32)"
    done > "$file"
  )
fi
unset GENESIS_PG_PASSWORD GENESIS_NEO_PASSWORD GENESIS_EMBED_TOKEN
docker compose --env-file "$file" up -d --build --wait --wait-timeout 180
