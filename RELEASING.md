# Releasing (not yet active)

Everything stays local until the owner says it's ready. This file is the checklist for that day.

## Pieces

- **GitHub Release.** This holds only the small `imm_stack_install` binaries, built by GoReleaser from `.goreleaser.yaml`, plus `checksums.txt`. Bundles are never release assets.
- **Install scripts.** `install.sh` (curl, macOS and Linux) and `install.ps1` (`irm | iex`, Windows) download the binary for the platform from the latest release, check its SHA256, put it on `PATH`, then run `imm_stack_install -install`.
- **Bundle hosting.** To be decided (an S3/R2 bucket, a CDN or similar). It serves `imm_stack_bundle_<os>_<arch>.tar.gz` and `.sha256` for each platform. The binary learns the base URL from:
  1. `IMM_STACK_BUNDLE_URL`
  2. the `bundle_url` setting (`imm_stack_install -settings bundle_url: https://...`)
  3. `-X github.com/Macioa/imm_stack_install/internal/install.DefaultBaseURL=...` set in `.goreleaser.yaml`

## Going public

1. Choose bundle hosting. Set `DefaultBaseURL` in `.goreleaser.yaml` ldflags.
2. Build bundles for windows/amd64, darwin/arm64, darwin/amd64, linux/amd64 and linux/arm64. Run `go run ./tools/bundler` on each, or add a matrix workflow. Upload them with their `.sha256` files.
3. Create the GitHub repo `Macioa/imm_stack_install` and push `main`. This needs the owner's consent.
4. Set `REPO` in `install.sh` and `install.ps1` if the repo name differs.
5. Tag `v0.1.0` and push the tag. `.github/workflows/release.yml` runs GoReleaser, which publishes the binaries and checksums.
6. Smoke test on each OS:
   ```sh
   curl -fsSL https://raw.githubusercontent.com/Macioa/imm_stack_install/main/install.sh | sh
   ```
   ```powershell
   irm https://raw.githubusercontent.com/Macioa/imm_stack_install/main/install.ps1 | iex
   ```
   Then run `imm_stack_install -init smoke -sqlite`.

## Later releases

- Port updates (`UPDATING.md`): rebuild and re-upload the bundles, then tag a new version.
- Tool-only fixes: tag a new version. Bundles stay the same unless `PORT_SOURCE` changed.

Downloads via `curl` and `irm` don't get the quarantine flag, so macOS Gatekeeper doesn't block the binary.
