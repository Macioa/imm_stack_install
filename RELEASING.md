# Releasing

The repo is public at `Macioa/imm_stack_install`.

## Pieces

- **Tool releases** (`v0.1.0`, `v0.1.1`, …). Tagging `v*` runs `.github/workflows/release.yml`, which uses GoReleaser to publish the small `imm_stack_install` binaries for each platform plus `checksums.txt`.
- **The `bundles-<short sha>` releases.** Each port has its own prerelease, named after the ImmutableStack commit it ports, holding `imm_stack_bundle_<os>_<arch>.tar.gz`, the mobile bundle and their `.sha256` for each platform. A binary only downloads its own port's bundles: the generators and the bundle pin the same library versions, so a newer bundle breaks an older binary. Binaries up to v1.0.1-beta-alpha.2 read the older `bundles` release: never replace its toolchain bundles. Rebuilding a bundle replaces its asset in place with `gh release upload bundles-<short sha> … --clobber`. Release assets live outside git, so replacing one leaves no history. Because it's a prerelease that's never marked "latest", `releases/latest` always points at the newest tool release.
- **Install scripts.** `install.sh` (curl, macOS and Linux) and `install.ps1` (`irm | iex`, Windows) download the binary for the platform from the latest tool release, check its SHA256, put it on `PATH`, then run `imm_stack_install -install`.
- **Where `-install` looks for the bundle**, in order:
  1. `-install -url <base>`
  2. `IMM_STACK_BUNDLE_URL`
  3. the `bundle_url` setting (`imm_stack_install -settings bundle_url: https://...`)
  4. `DefaultBaseURL` in `internal/install/install.go`: `https://github.com/Macioa/imm_stack_install/releases/download/bundles-<short sha>`, from `versions/port_main.json`

- **The dev kit** (`imm_stack_devkit_windows_amd64.tar.gz` and `.sha256`, also on `bundles`). The official Windows installers for the apps in ImmutableStack's `scripts/dev_kit.md` (Claude Code, Docker Desktop, DBeaver Community, Postman, GitHub Desktop). `-devkit` downloads it in place of the bundle. Rebuild it with `tools/devkit/pack.sh <out dir>`, commit the `versions/devkit.json` it rewrites, and upload both files with `--clobber`; the file names must match `Items` in `internal/devkit`.

## Building and publishing bundles

Run the manual "Build bundle" workflow once per platform. It uploads straight to the port's `bundles-<short sha>` release, and makes that release the first time.

```sh
gh workflow run bundle.yml -f platform=windows_amd64
gh workflow run bundle.yml -f platform=linux_amd64
gh workflow run bundle.yml -f platform=linux_arm64
gh workflow run bundle.yml -f platform=darwin_arm64
gh workflow run bundle.yml -f platform=darwin_amd64
```

To build one locally instead (on the matching OS):

```sh
go run ./tools/bundler -out dist
gh release upload bundles-<short sha> dist/imm_stack_bundle_<os>_<arch>.tar.gz dist/imm_stack_bundle_<os>_<arch>.tar.gz.sha256 --clobber
```

Each build rewrites its platform's entry in `versions/bundle_main.json`; commit it. After publishing, run the checklist in [PNPM.md](PNPM.md) against the published bundle with a fresh tool home.

## Tool releases

1. Merge to `main`.
2. Tag `vX.Y.Z` and push the tag. GoReleaser publishes the binaries and checksums.
3. Smoke test on each OS:
   ```sh
   curl -fsSL https://raw.githubusercontent.com/Macioa/imm_stack_install/main/install.sh | sh
   ```
   ```powershell
   irm https://raw.githubusercontent.com/Macioa/imm_stack_install/main/install.ps1 | iex
   ```
   Then run `imm_stack_install -init smoke -sqlite`.

## When to do what

- **Port updates** (`UPDATING.md`): rebuild and republish every platform's bundle. Tag a tool release too if any Go code changed.
- **Tool-only fixes:** tag a new version. Bundles stay the same.

Downloads via `curl` and `irm` don't get the quarantine flag, so macOS Gatekeeper doesn't block the binary.
