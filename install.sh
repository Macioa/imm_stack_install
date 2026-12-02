#!/bin/sh
# Installs imm_stack_install from the latest GitHub Release, then streams the toolchain bundle.
#   curl -fsSL https://raw.githubusercontent.com/Macioa/imm_stack_install/main/install.sh | sh
set -eu

REPO="${IMM_STACK_REPO:-Macioa/imm_stack_install}"
BIN_DIR="${IMM_STACK_BIN_DIR:-$HOME/.local/bin}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

tag=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -1)
[ -n "$tag" ] || { echo "Could not find the latest release of $REPO" >&2; exit 1; }
archive="imm_stack_install_${os}_${arch}.tar.gz"
base="https://github.com/$REPO/releases/download/$tag"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
echo "Downloading imm_stack_install $tag ($os/$arch)..."
curl -fL --progress-bar "$base/$archive" -o "$tmp/$archive"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"

expected=$(grep " $archive\$" "$tmp/checksums.txt" | cut -d' ' -f1)
actual=$( (command -v sha256sum >/dev/null && sha256sum "$tmp/$archive" || shasum -a 256 "$tmp/$archive") | cut -d' ' -f1)
[ "$expected" = "$actual" ] || { echo "Checksum mismatch for $archive" >&2; exit 1; }

tar -xzf "$tmp/$archive" -C "$tmp"
mkdir -p "$BIN_DIR"
install -m 0755 "$tmp/imm_stack_install" "$BIN_DIR/imm_stack_install"
echo "Installed to $BIN_DIR/imm_stack_install"
case ":$PATH:" in *":$BIN_DIR:"*) ;; *) echo "Add $BIN_DIR to your PATH." ;; esac

"$BIN_DIR/imm_stack_install" -install
