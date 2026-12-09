#!/usr/bin/env sh
# Builds imm_stack_devkit_windows_amd64.tar.gz (+ .sha256) from the official Windows installers
# for the apps in ImmutableStack's scripts/dev_kit.md. File names must match internal/devkit Items.
#
# Downloads only what is missing. An installer already in <out>/devkit (or in -from <dir>) is
# reused when its sha256 matches versions/devkit.json; apps not yet recorded are reused as found.
# Never fetches a newer version on its own: UPDATE="claude docker" re-downloads only the named
# apps, and only when the user agreed to that version update (CLAUDE.md, "Dev kit").
#
# Usage: [UPDATE="id ..."] tools/devkit/pack.sh <out dir> [-from <dir with installers>]
# Writes versions/devkit.json (this platform) at the end; commit it with the rebuild.
# Publish: gh release upload bundles <out>/imm_stack_devkit_windows_amd64.tar.gz{,.sha256} --clobber
set -eu
repo=$(cd "$(dirname "$0")/../.." && pwd)
out=$(cd "${1:?out dir}" && pwd)
from=""; [ "${2:-}" = "-from" ] && from="${3:?-from dir}"
work="$out/devkit"
mkdir -p "$work" && cd "$work"
update=" ${UPDATE:-} "

# recorded <id>: the sha256 versions/devkit.json holds for an app ("" when none)
recorded() { python -c "import json,sys;d=json.load(open(sys.argv[1]));print(d.get('platforms',{}).get('windows_amd64',{}).get('apps',{}).get(sys.argv[2],{}).get('sha256',''))" "$repo/versions/devkit.json" "$1"; }

# have <id> <file>: true when a reusable copy is in place (copied in from -from if needed)
have() {
  case "$update" in *" $1 "*) rm -f "$2"; return 1;; esac
  [ -f "$2" ] || { [ -n "$from" ] && [ -f "$from/$2" ] && cp "$from/$2" "$2"; } || return 1
  want=$(recorded "$1"); [ -z "$want" ] && return 0
  [ "$(sha256sum "$2" | cut -d' ' -f1)" = "$want" ] && return 0
  echo "$2 differs from versions/devkit.json; re-downloading" >&2; rm -f "$2"; return 1
}

# fetch <file> <url> [sha256]
fetch() { echo "downloading $1"; curl -fsSL -o "$1" "$2"; [ -z "${3:-}" ] || [ "$(sha256sum "$1" | cut -d' ' -f1)" = "$3" ] || { echo "$1 checksum mismatch" >&2; rm -f "$1"; exit 1; }; }

if ! have claude claude.exe; then
  base=https://downloads.claude.ai/claude-code-releases
  v=$(curl -fsSL "$base/latest")
  want=$(curl -fsSL "$base/$v/manifest.json" | python -c "import sys,json;print(json.load(sys.stdin)['platforms']['win32-x64']['checksum'])")
  fetch claude.exe "$base/$v/win32-x64/claude.exe" "$want"
fi
# Pinned release (from the winget manifest Anthropic.Claude); bump URL and sha together.
have claude_desktop ClaudeSetup.exe || fetch ClaudeSetup.exe "https://downloads.claude.ai/releases/win32/x64/18.19841.1/Claude-8de9990d09702d40816f7eba4cbf8cdb52d52f5b.exe" 6d49474f17c8b6ce3ea6583ec70c5f2dfa0a4b0eaeb40d2120eecead92510ee6
have docker DockerDesktopInstaller.exe || fetch DockerDesktopInstaller.exe "https://desktop.docker.com/win/main/amd64/Docker%20Desktop%20Installer.exe"
have dbeaver dbeaver-ce-setup.exe || fetch dbeaver-ce-setup.exe "https://dbeaver.io/files/dbeaver-ce-latest-x86_64-setup.exe"
have postman PostmanSetup.exe || fetch PostmanSetup.exe "https://dl.pstmn.io/download/latest/win64"
have github GitHubDesktopSetup.exe || fetch GitHubDesktopSetup.exe "https://central.github.com/deployments/desktop/desktop/latest/win32"

name=imm_stack_devkit_windows_amd64.tar.gz
tar -czf "$out/$name" claude.exe ClaudeSetup.exe DockerDesktopInstaller.exe dbeaver-ce-setup.exe PostmanSetup.exe GitHubDesktopSetup.exe
cd "$out" && sha256sum "$name" > "$name.sha256"
ls -la "$out/$name"

# Record this platform's dev kit versions (run from the repo root)
cd "$repo" && go run ./tools/versions devkit -dir "$out"
