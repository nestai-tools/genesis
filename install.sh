#!/bin/sh
set -eu
usage() { echo "Usage: ./install.sh [--bin-dir DIR] [--no-path]"; }
dest="$HOME/.local/bin"
update=yes
while [ "$#" -gt 0 ]; do
  case "$1" in
    --bin-dir) [ "$#" -ge 2 ] || { usage; exit 2; }; dest=$2; shift ;;
    --no-path) update=no ;;
    --help|-h) usage; exit 0 ;;
    *) usage; exit 2 ;;
  esac
  shift
done
case "$dest" in /*) ;; *) echo "Use an absolute installation directory." >&2; exit 2 ;; esac
case "$(uname -s)" in
  Linux) system=linux ;;
  Darwin) system=darwin ;;
  *) echo "Unsupported operating system." >&2; exit 1 ;;
esac
source_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
if [ ! -f "$source_dir/genesis" ]; then
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) echo "Unsupported CPU." >&2; exit 1 ;;
  esac
  source_dir="$source_dir/dist/genesis-$system-$arch"
fi
if [ ! -f "$source_dir/SHA256SUMS" ]; then
  echo "Extract a Genesis Linux or macOS release first, or run make release in the source tree." >&2
  exit 1
fi
expected=$(awk '$2=="genesis"{print $1}' "$source_dir/SHA256SUMS")
mkdir -p "$dest"
if [ -d "$dest/genesis" ]; then
  echo "Cannot replace directory $dest/genesis." >&2
  exit 1
fi
temp=$(mktemp "$dest/.genesis.XXXXXXXX")
trap 'rm -f -- "$temp"' EXIT
cp "$source_dir/genesis" "$temp"
if [ "$system" = darwin ]; then
  actual=$(shasum -a 256 < "$temp")
else
  actual=$(sha256sum < "$temp")
fi
[ "${actual%% *}" = "$expected" ] || { echo "Genesis checksum mismatch." >&2; exit 1; }
chmod 755 "$temp"
mv -f "$temp" "$dest/genesis"
echo "Installed $dest/genesis"
case ":$PATH:" in *":$dest:"*) exit 0 ;; esac
if [ "$update" = yes ] && [ "$dest" = "$HOME/.local/bin" ]; then
  profile="$HOME/.profile"
  case "${SHELL:-}" in
    *zsh) profile="$HOME/.zprofile" ;;
    *bash) if [ -f "$HOME/.bash_profile" ]; then profile="$HOME/.bash_profile"; fi ;;
  esac
  line='case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) export PATH="$HOME/.local/bin:$PATH" ;; esac'
  if ! grep -Fqx "$line" "$profile" 2>/dev/null; then printf '\n%s\n' "$line" >> "$profile"; fi
  echo "PATH updated in $profile. Log in again to use genesis."
else
  echo "Add $dest to PATH to use genesis."
fi
