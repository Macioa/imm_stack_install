# imm_stack_install: agent rules

A Go port and installer for ImmutableStack `beta`. Read [README.md](README.md) first, then
[UPDATING.md](UPDATING.md) to re-port, [RELEASING.md](RELEASING.md) to publish, and [PNPM.md](PNPM.md)
before touching pnpm, the store or the installer.

## Rules

1. **Init is a cached copy, not a port.** TS init runs `mix phx.new` and then changes files. The
   bundler runs that real init once and ships the finished output, so `-init` only copies it and
   rewrites names, paths and secrets. Never translate init code to Go. The cached output is
   preformatted.
   Deps are installed from the bundle the first time, and every project gets its own `deps/`,
   `_build` and `node_modules`: real copies, never links to the bundle or to another project.
   There is no `-cache` option and no shared dependency cache.
2. **Priorities, in order:** (1) post-init commands must work on live apps the user has already
   changed, so they are hand ports that read and modify the project, never cached output;
   (2) speed. Init should be near instant because `-install` already downloaded everything.
3. **Every flag `immutable -init` takes is supported, except `-cache` and `-sqlite`.** A new TS flag
   means a port change. `-cache` is deliberately left out (see rule 1).
   **Projects are Postgres only.** The port has no `-sqlite` option: `-init` never makes a SQLite
   project, and the bundler runs and ships only the Postgres init. Don't add SQLite back to
   `-init`, the flags or the bundle.
4. **Never modify the ImmutableStack repo from this work.** Read it, diff it, file issues on it
   when asked, but don't edit it.
5. **Fix ported behavior in ImmutableStack, never here.** This repo mirrors the TS tool; a fix made
   only in the port is lost or contradicted at the next re-port. If ported output is wrong, report
   it (or fix it in ImmutableStack when asked) and re-port. Only code that exists solely in the port
   (installer, bundler, snapshot rewriting, secret replacement) is fixed here.
6. **Secrets are never shared between projects.** Cached output holds the bundler's secrets; the
   port-only code in `internal/snapshot` replaces every `secret_key_base` and signing salt with a
   fresh random value. Keep it that way.
7. **The installer binary is small.** The GitHub Release holds only the binary and checksums;
   `-install` downloads everything else (the bundle) with a progress display. Users never need Go.
8. **Every download and install uses `internal/progress`, in the terminal and the browser.** A
   command that downloads or installs anything calls `progress.StartWeb` before the first one
   starts (it opens the page in the default browser) and `progress.Complete(err)` when it ends.
   Each piece of work is shown with `progress.New` (bytes), `progress.NewInstall` (counted steps)
   or `progress.Step` (one unit of work); no bare `fmt` progress lines. The page is served by the
   Go binary itself (no Node, Express or Go on the user's machine) and shows the ImmutableStack
   logo. `IMM_STACK_NO_BROWSER=1` or `CI` skips the page; the terminal bars always show. `-install`
   is the reference use.
9. **Track every dependency version in `versions/`, and update it in the same commit as the change.**
   Five JSON files, one owner each (details in "Versions" below). "Every dependency" means all of
   them: toolchain pins (`versions.sh` plus the port-only `PNPM_VERSION`), CLI tools (AgentSync,
   graphify, oxfmt, create-vite, create-expo-app, ...), every hex package and every npm package.
   Go modules are not part of ImmutableStack: manage them in `go.mod` like any app, never in
   `versions/`. A record left behind its source is a bug.
   - **On every port:** `go run ./tools/versions port -src <ImmutableStack> -ref <commit>` rewrites
     `port_main.json` and `port_expo.json`. Then read the diff: the scanner only sees literal pins in
     the TS sources, so add by hand any pin written another way and say so in the commit.
   - **On every bundle rebuild:** `tools/bundler` rewrites its platform's entry in `bundle_main.json`
     (resolved versions from the init runs' `mix.lock` and `pnpm-lock.yaml`). Commit that file for
     each platform rebuilt; a CI build's entry must be copied back from its run. The mobile bundle
     writes `bundle_expo.json` the same way once it exists.
   - **On every dev kit rebuild:** `tools/devkit/pack.sh` rewrites its platform's entry in
     `devkit.json` (each installer's version, source and sha256). Commit it.

10. **Rebuild or download only what is missing or out of date. Never go fishing for updates.**
   - **Bundle:** rebuild a platform's bundle only when the declared versions (`port_main.json`
     without `meta`) differ from what that bundle was built from. Compare with
     `go run ./tools/versions port -ref <bundle meta.source>`. If they are the same, don't rebuild
     and don't ask; say it's current. When a rebuild is needed, run `tools/bundler -keep` so the
     clone, mise toolchains and pnpm cache are reused. Only the deps whose declarations changed
     get resolved again.
   - **Pins are hard.** `PNPM_VERSION` and every toolchain pin are exact versions; never `latest`
     or a range. Don't bump a pin, re-resolve deps or check for newer versions without the user's
     consent.
   - **Dev kit:** `tools/devkit/pack.sh` downloads only installers that are missing (reuse
     `<out>/devkit` or `-from ~/.imm_stack_install/downloads/devkit`, checked against
     `devkit.json`). A newer version of an app already in the kit is a prompt to the user, never an
     automatic download; with their OK, run `UPDATE="<id> ..." pack.sh`. A new app gets a pinned URL
     and sha256 where its vendor publishes one (Claude Desktop: the winget manifest).
   - **Users:** `-install` and `-devkit` re-download only when nothing is installed or the published
     `.sha256` differs from the stamp of what is installed (`install.Current`).

## Versions

| File | What it holds | Written by |
|---|---|---|
| `versions/port_main.json` | What the ported ImmutableStack commit declares for the main stack. `meta`: repo, branch, commit, description, `ported_at`. Then toolchain pins, tools, hex and npm requirements | `tools/versions port`, on every port. The bundler and `release.yml` read `meta.commit` |
| `versions/port_expo.json` | The same commit's declarations for mobile (Expo) apps: `add_mobile` sources only. Same `meta` | `tools/versions port`, on every port |
| `versions/bundle_main.json` | `meta`: description, `last_run` per OS/arch. `platforms`: per OS/arch, what the main bundle actually holds. Entry `meta`: source commit, build time, archive, sha256; then toolchain, resolved hex and npm | `tools/bundler`, on every bundle build (its OS/arch only) |
| `versions/bundle_expo.json` | The same for the mobile bundle; `platforms` is empty until it exists | The mobile bundler (planned) |
| `versions/devkit.json` | `meta`: description, `last_run` per OS/arch. `platforms`: per OS/arch, entry `meta` (build time, archive, sha256, size) and `apps` (each installer's version, source and sha256) | `tools/devkit/pack.sh`, on every dev kit rebuild (its OS/arch only) |

Every record keeps what identifies it in a `meta` node with a last run date: `ported_at` for the
port records, and `last_run` with one date per OS/arch for records each OS/arch builds on its own.
A bundle entry whose `meta.source` differs from `port_main.json`'s `meta.commit` is stale.
`"unverified"` marks a value nobody has checked yet.

## Port-only commands

- `-install` also sets up coding agents (`internal/agents`): it finds Claude Code and Cursor, installs graphify (not its skill: `graphify <agent> install` is per project, so `-init` runs it in the new project), registers `-mcp` as the `immutable` MCP server at user scope, checks the bundled AgentSync and saves the `agents` setting. With no agent found it asks for the install folder in the terminal and in a pop up on the progress page. `-install -agents` reruns only that step.
- When `-install` finishes with no failed step, the progress page swaps its download and install lists
  for one success message. A run with a failed step (soft ones included) keeps the lists so the failure shows.
- After a successful `-install` (not `-install -agents`), `internal/tools` offers optional tools. The terminal asks
  "Install tools for mobile development?" and (Windows) "Download the dev kit and pick dev tools to install?"
  (Enter or closed stdin is no, so scripted installs never wait). The progress page shows the same as an
  Optional section of icon tiles: Tools for mobile development (the mobile bundle), Dev tools (downloads the
  dev kit, then shows a tile per app; each click installs that one app) and Clean up. The process ends once
  the terminal is answered and every started job finished. The success message sits above the tiles.
  Tile icons are small inline SVGs (`icons` in `internal/progress/web.html`); Go passes only the icon's name.
  Clean up waits for running dev kit installers, greys out their tiles and lets Dev tools download again.
  Toolchain on PATH (`internal/userpath`, Windows, only while something is missing) appends `home.Bins()` to
  the user PATH. Its terminal question comes last, so scripted answers to the earlier ones keep their order.
  Once the installer exits, the page greys out every tile and says to run `-install` again to use them.
- `-install` copies the bundled Hex and rebar to the user's own mix home (`MIX_HOME`, else `~/.mix`) when it has no
  Hex (`internal/install/hex.go`). Store priming stops after 10 minutes (`primeLimit`) and logs pnpm to `prime.log`
  in the tool home.
- `-mcp` is a Go port of ImmutableStack's `mcp/` (stdio). `internal/mcp/tools.json` is copied verbatim from `mcp/tools.json`; re-copy it when that changes.
- `-devkit` is separate from the main install (`internal/devkit`), Windows only for now:
  - It never runs or needs the main install, and downloads nothing before `-devkit` runs.
  - It downloads the whole dev kit archive at once (with rule 8 progress), then lists every app.
    A kit already downloaded and current is not downloaded again (rule 10).
  - Each app installs on its own, only when picked, from the terminal (numbers, `a` for all) or its
    Install tile on the browser page. Nothing installs automatically; each installer runs in its
    own window and a failed one can be retried.
  - "Delete downloads" (`d` in the terminal or `-devkit -delete`; the page has no delete tile, Clean up does it) removes the
    downloaded installers after running installers finish. Installed apps stay installed.
  - Rebuild the archive with `tools/devkit/pack.sh` (rule 9) when an app or its version changes.
- Clean up (`internal/cleanup`) removes the dev kit downloads and install leftovers (`.partial` staging dirs,
  the previous install kept as `.old`). It never removes the toolchain, snapshot, stores or installed apps.

9. **The bundle ships immgit and `-install` puts it on PATH.** The ImmutableStack MCP git tool runs
   `immgit` when the `gitDom` setting is set, so every install needs it. The bundler downloads the
   [ImmGit](https://github.com/Macioa/ImmGit) release pinned by `IMMGIT_VERSION` in `versions/port_main.json`
   into `toolchain/bin` (first on PATH for every command the tool runs); `-install` copies it next to
   the `imm_stack_install` binary. Bump the pin to the latest ImmGit release with each re-port.

## Mobile bundle

- The pnpm packages only Expo / React Native / mobile testing use are in a separate
  **mobile bundle** (`imm_stack_mobile_bundle_<os>_<arch>.tar.gz` on the port's `bundles-<short sha>` release, `internal/mobilekit`).
  It downloads only when the user picks "Tools for mobile development" after `-install` (rule 8 progress,
  rule 10: a current one is not downloaded again), and its files are merged into the tool's pnpm store,
  so `-add_mobile` installs from disk. The main bundle must not carry them.
  Build it with `go run ./tools/bundler -mobile` against a home installed from the current main bundle
  (IMM_STACK_HOME): it packs the store files `-init` + `-add_mobile` add. Rebuild it after any main bundle rebuild.

## Status

- Re-ported to the `beta` commit in `versions/port_main.json` (2026-12-31, ImmutableStack pull requests 115 to 120): plan changes, admin log, appeals and AssetStream. Projects are Postgres only. Check with step 1 of UPDATING.md
  before assuming the port is current. Speed targets and techniques: [PERFORMANCE.md](PERFORMANCE.md).
- Tool releases carry the ImmutableStack version they port (`v1.0.1-beta-alpha.4`); installer-only fixes add a digit (`v1.0.1-beta-alpha.1.2`). Don't tag without asking.
- Bundles for every platform (`windows_amd64`, `linux_amd64`, `linux_arm64`, `darwin_arm64` and `darwin_amd64`) are rebuilt for that commit and published on its own `bundles-812bec5` release (RELEASING.md). `versions/bundle_main.json` says which platforms are current. The `linux_amd64` bundle was built on Ubuntu 24.04 (glibc 2.39): the "Build bundle" workflow's `ubuntu-latest` runner makes an Erlang that needs glibc 2.43 and won't start on Ubuntu 24.04. Don't trigger bundle builds without asking.
- Every CI workflow runs manually only, except "End-to-end tests" (`e2e.yml`), which runs on each pull request to `main`.
- `test/` is ImmutableStack's two end-to-end suites, driven by this repo's binary and bundle ([test/README.md](test/README.md)). Re-copy them with each port; the installer's own edits are listed there.
