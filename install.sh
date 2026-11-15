#!/usr/bin/env bash
# jumpsipidy tools launcher for Linux:  curl -fsSL <raw url>/install.sh | bash
set -euo pipefail
REPO="${JUMPSIPIDY_REPO:-Jumpsipidy/jumpsipidy-tools}"

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "jumpsipidy: unsupported CPU $(uname -m)" >&2; exit 1 ;;
esac

dir="${XDG_CACHE_HOME:-$HOME/.cache}/jumpsipidy"
mkdir -p "$dir"
printf '\033[1;36m  jumpsipidy tools\033[0m  downloading latest build...\n'
curl -fL --progress-bar "https://github.com/$REPO/releases/latest/download/jumpsipidy-linux-$arch" -o "$dir/jumpsipidy.new"
chmod +x "$dir/jumpsipidy.new"
mv "$dir/jumpsipidy.new" "$dir/jumpsipidy"

# stdin is this script when piped from curl, so hand the app the real terminal
exec "$dir/jumpsipidy" "$@" </dev/tty
