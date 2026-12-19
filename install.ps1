# Installs imm_stack_install from the latest GitHub Release, then streams the toolchain bundle.
#   irm https://raw.githubusercontent.com/Macioa/imm_stack_install/main/install.ps1 | iex
# While the repo is private, set $env:GH_TOKEN (a token that can read it).
$ErrorActionPreference = "Stop"

$repo = if ($env:IMM_STACK_REPO) { $env:IMM_STACK_REPO } else { "Macioa/imm_stack_install" }
$binDir = if ($env:IMM_STACK_BIN_DIR) { $env:IMM_STACK_BIN_DIR } else { Join-Path $env:LOCALAPPDATA "imm_stack_install\bin" }
$token = if ($env:GH_TOKEN) { $env:GH_TOKEN } else { $env:GITHUB_TOKEN }
$arch = if ([Environment]::Is64BitOperatingSystem) { if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" } } else { throw "32-bit Windows is not supported." }
$headers = @{}
if ($token) { $headers.Authorization = "Bearer $token" }

$release = Invoke-RestMethod "https://api.github.com/repos/$repo/releases/latest" -Headers $headers
$archive = "imm_stack_install_windows_$arch.zip"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
New-Item -ItemType Directory -Force $tmp | Out-Null

# Release assets download through the API, which also works for private repos
function Get-Asset($name) {
    $asset = $release.assets | Where-Object { $_.name -eq $name } | Select-Object -First 1
    if (-not $asset) { throw "Release $($release.tag_name) has no asset $name" }
    Invoke-WebRequest $asset.url -Headers ($headers + @{ Accept = "application/octet-stream" }) -OutFile (Join-Path $tmp $name)
}

Write-Output "Downloading imm_stack_install $($release.tag_name) (windows/$arch)..."
Get-Asset $archive
Get-Asset "checksums.txt"

$expected = ((Get-Content (Join-Path $tmp "checksums.txt")) | Where-Object { $_ -match " $archive$" }) -split '\s+' | Select-Object -First 1
$actual = (Get-FileHash (Join-Path $tmp $archive) -Algorithm SHA256).Hash.ToLower()
if ($expected -ne $actual) { throw "Checksum mismatch for $archive" }

Expand-Archive (Join-Path $tmp $archive) -DestinationPath $tmp -Force
New-Item -ItemType Directory -Force $binDir | Out-Null
Copy-Item (Join-Path $tmp "imm_stack_install.exe") $binDir -Force
Remove-Item $tmp -Recurse -Force

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (($userPath -split ";") -notcontains $binDir) {
    [Environment]::SetEnvironmentVariable("Path", "$binDir;$userPath", "User")
    Write-Output "Added $binDir to your user PATH. This window is ready; restart other open terminals to use it."
}
$env:Path = "$binDir;$env:Path"

& (Join-Path $binDir "imm_stack_install.exe") -install
