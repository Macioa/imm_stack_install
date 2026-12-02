#!/bin/sh
# Installs imm_stack_install from the latest GitHub Release, then streams the toolchain bundle.
#   curl -fsSL https://raw.githubusercontent.com/Macioa/imm_stack_install/main/install.sh | sh
# While the repo is private, set GH_TOKEN (a token that can read it).
set -eu

REPO="${IMM_STACK_REPO:-Macioa/imm_stack_install}"
BIN_DIR="${IMM_STACK_BIN_DIR:-$HOME/.local/bin}"
TOKEN="${GH_TOKEN:-${GITHUB_TOKEN:-}}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac
archive="imm_stack_install_${os}_${arch}.tar.gz"

api() {
  if [ -n "$TOKEN" ]; then curl -fsSL -H "Authorization: Bearer $TOKEN" "$@"; else curl -fsSL "$@"; fi
}

# Release assets download through the API, which also works for private repos
release=$(api "https://api.github.com/repos/$REPO/releases/latest") || { echo "No release found for $REPO" >&2; exit 1; }
tag=$(printf '%s' "$release" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -1)
asset_url() {
  printf '%s' "$release" | tr ',' '\n' | grep -v '^[[:space:]]*$' | grep -B3 "\"name\": *\"$1\"" | sed -n 's/.*"url": *"\([^"]*\/assets\/[0-9]*\)".*/\1/p' | head -1
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
echo "Downloading imm_stack_install $tag ($os/$arch)..."
api -H "Accept: application/octet-stream" "$(asset_url "$archive")" -o "$tmp/$archive"
api -H "Accept: application/octet-stream" "$(asset_url checksums.txt)" -o "$tmp/checksums.txt"

expected=$(grep " $archive\$" "$tmp/checksums.txt" | cut -d' ' -f1)
actual=$( (command -v sha256sum >/dev/null && sha256sum "$tmp/$archive" || shasum -a 256 "$tmp/$archive") | cut -d' ' -f1)
[ "$expected" = "$actual" ] || { echo "Checksum mismatch for $archive" >&2; exit 1; }

tar -xzf "$tmp/$archive" -C "$tmp"
mkdir -p "$BIN_DIR"
install -m 0755 "$tmp/imm_stack_install" "$BIN_DIR/imm_stack_install"
echo "Installed to $BIN_DIR/imm_stack_install"
case ":$PATH:" in *":$BIN_DIR:"*) ;; *) echo "Add $BIN_DIR to your PATH." ;; esac

"$BIN_DIR/imm_stack_install" -install
