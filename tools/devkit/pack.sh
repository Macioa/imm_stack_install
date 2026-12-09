#!/usr/bin/env sh
# Builds imm_stack_devkit_windows_amd64.tar.gz (+ .sha256) from the official Windows installers
# for the apps in ImmutableStack's scripts/dev_kit.md. File names must match internal/devkit Items.
# Usage: tools/devkit/pack.sh <out dir>
# Writes versions/devkit.json (this platform) at the end; commit it with the rebuild.
# Publish: gh release upload bundles <out>/imm_stack_devkit_windows_amd64.tar.gz{,.sha256} --clobber
set -eu
repo=$(cd "$(dirname "$0")/../.." && pwd)
out=$(cd "${1:?out dir}" && pwd)
work="$out/devkit"
rm -rf "$work" && mkdir -p "$work" && cd "$work"

base=https://downloads.claude.ai/claude-code-releases
v=$(curl -fsSL "$base/latest")
curl -fsSL -o claude.exe "$base/$v/win32-x64/claude.exe"
want=$(curl -fsSL "$base/$v/manifest.json" | python -c "import sys,json;print(json.load(sys.stdin)['platforms']['win32-x64']['checksum'])")
[ "$(sha256sum claude.exe | cut -d' ' -f1)" = "$want" ] || { echo "claude.exe checksum mismatch" >&2; exit 1; }

curl -fsSL -o DockerDesktopInstaller.exe "https://desktop.docker.com/win/main/amd64/Docker%20Desktop%20Installer.exe"
curl -fsSL -o dbeaver-ce-setup.exe "https://dbeaver.io/files/dbeaver-ce-latest-x86_64-setup.exe"
curl -fsSL -o PostmanSetup.exe "https://dl.pstmn.io/download/latest/win64"
curl -fsSL -o GitHubDesktopSetup.exe "https://central.github.com/deployments/desktop/desktop/latest/win32"

name=imm_stack_devkit_windows_amd64.tar.gz
tar -czf "$out/$name" claude.exe DockerDesktopInstaller.exe dbeaver-ce-setup.exe PostmanSetup.exe GitHubDesktopSetup.exe
cd "$out" && sha256sum "$name" > "$name.sha256"
echo "claude $v" && ls -la "$out/$name"

# Record this platform's dev kit versions (run from the repo root)
cd "$repo" && go run ./tools/versions devkit -dir "$out"
