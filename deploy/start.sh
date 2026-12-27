#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
umask 077
file="${GENESIS_INDEX_ENV:-${XDG_CONFIG_HOME:-$HOME/.config}/genesis/indexes.env}"
mkdir -p "$(dirname "$file")"
if [ ! -e "$file" ]; then
  (
    set -C
    printf 'GENESIS_NEO_PASSWORD=%s\n' "$(openssl rand -hex 32)" > "$file"
  )
fi
unset GENESIS_NEO_PASSWORD
docker compose --env-file "$file" up -d --wait --wait-timeout 180
