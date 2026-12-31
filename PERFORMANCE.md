# Performance: profiling and techniques

Target: every command other than a download or install finishes in under 10 s on a fresh tool home.
The pnpm findings from the first port are in [PNPM.md](PNPM.md) and still apply. This file adds
what the 2026-12-06 re-port (ImmutableStack beta `0def5b3`) needed.

## How to profile

```sh
export IMM_STACK_HOME=<fresh dir> IMM_STACK_NO_BROWSER=1 IMM_STACK_TRACE=1
imm_stack_install -install -url file://<repo>/dist
imm_stack_install -init p && cd p_umbrella
imm_stack_install -add_auth            # ... each command
```

- `[time] ...` lines (per command) give the format pass and the total.
- `IMM_STACK_TRACE=1` prints `[trace] <seconds> <command> (<caller>)` for every subprocess the tool
  runs. Almost all time is in subprocesses (`mix`, `pnpm`, `oxfmt`), so the trace shows where it goes.
- For silent gaps, pipe the output through a timestamping loop (`while read l; do ... date ...`).
- Profile on a fresh tool home, and run each command on a project that went through the earlier ones,
  like a user would. A second run hides first-run costs (see PNPM.md).

## Results: Linux amd64 (WSL2, fresh tool home, local bundle file)

| Command | Before | After |
|---|---|---|
| `-install` (local file, includes store priming) | 7.4 s | 7.4 s (install, exempt) |
| `-init` (postgres) | 0.5 s | 0.5 s |
| `-gen_channel` | 1.2 s | 1.2 s |
| `-gen <genfile>` | 2.0 s | 2.0 s |
| `-add_api` | 1.4 s | 1.4 s |
| `-add_ui` | 1.5 s | 1.5 s |
| `-add_auth` | 11.5 s | 5.8 s (one UI) – 9.9 s (two UIs, two APIs) |
| `-add_db` | 2.0 s | 2.0 s |
| `-add_queue` | 2.5 s | 2.5 s |
| `-add_worker` | 1.7–5.2 s | 1.7–5.2 s |
| `-add_payments` | 11.2 s | 5.3–6.6 s |
| `-release` | < 0.1 s | < 0.1 s |

## Results: Windows amd64 (fresh tool home, local bundle file)

| Command | Before | After |
|---|---|---|
| `-install` (local file, includes store priming) | — | 269 s (install, exempt) |
| `-init` | 37–99 s (own copies of deps, copied by the tool itself) | 8.0–11.7 s (copied by robocopy) |
| `-gen_channel` | 7.0 s | 1.6 s |
| `-gen <genfile>` | 3.1 s | 3.4 s |
| `-add_api` | 2.4 s | 2.2 s |
| `-add_ui` | 10.1 s | 2.1 s |
| `-add_auth` | 40.4 s | 15.8 s (**still over 10 s**, see below) |
| `-add_db` / `-add_queue` / `-add_worker` | 2.3–3.9 s | 2.1–3.2 s |
| `-add_payments` | 9.4 s | 8.7 s |
| `-release` | 0.1 s | 0.1 s |

## Techniques

1. **One `mix format` VM per batch, never per file.** Each `mix format` call boots the BEAM and loads
   the project's formatter plugins: 0.7–1.3 s each regardless of file count. Two ports formatted file by
   file:
   - `InjectPackagesToDepManager` used `FormatFirst` on every app's `mix.exs` in a loop (one VM per app;
     2.8 s in `-add_auth`). It now calls `fsgen.FormatPending(apps)` once before the loop.
   - `-add_payments` formatted after every injector (10 VMs, ~7 s). It now calls `fsgen.Flush()` once
     before each stage, queues its edits, and formats a file again only when a later edit of that same
     file needs formatted anchors (`editOnce` → `FormatPending([file])`).
   Rule: queue with `fsgen.Track`, and format with `FormatPending`/`Flush` on the whole set right before
   something needs formatted text. The command's final pass formats the rest.
2. **Skip work a compile does as a side effect.** `mix swagger.update` compiles the umbrella, and the
   project's custom compiler then runs a pnpm install and a Vite build of every UI (~4 s). The tool runs it
   with `IMM_RELEASE_SHAKE=true`, which the custom compiler already honors to skip UI builds; the next
   `mix compile` or server start builds the UIs as before.
3. **Order steps so later ones find their prerequisites.** `-add_auth` ran `swagger.update` before
   installing the UI packages it had just added, so the compile's own frozen pnpm install failed after
   ~1 s. It now installs first and runs `swagger.update` once, at the end.
4. **Ship pnpm's resolution metadata.** Post-init commands add packages to `apps/package.json`, so the
   offline install must re-resolve, which needs each package's abbreviated registry metadata
   (`pnpm_cache/v12/metadata`). The bundler fills it by re-resolving a copy of `apps/` with no lockfile and
   no `node_modules` (pnpm also reuses `node_modules/.pnpm/lock.yaml`, so moving only the lockfile
   resolves nothing) and ships it. `metadata-full` stays out (PNPM.md). Cost: +3 MB compressed.
5. **Fetch every command's Hex and npm packages at bundle time.** The bundler runs the TS
   `-add_payments`, `-add_queue`, `-add_worker` and (postgres) `-add_db -time_series -vector` on the
   sentinel project, so their `mix deps.get` and pnpm installs work offline (`mishka_pay` was missing).
6. **`--no-frozen-lockfile` on offline installs.** pnpm defaults to a frozen lockfile when `CI` is set; the
   generators change `package.json`, so a frozen install fails in CI shells.
7. **One pnpm store for every pnpm call (Windows: the biggest win).** The project's own mix aliases call
   pnpm too: `mix format` runs `pnpm exec oxfmt` and `mix deps.get` runs `pnpm install`. Those used pnpm's
   default store while the tool installs from its own, and every switch between stores makes pnpm delete
   and recreate `node_modules` ("Unexpected store location"): 6–17 s per switch on Windows, hidden inside
   `mix format`. `home.Env()` now sets `pnpm_config_store_dir`/`pnpm_config_cache_dir` (pnpm 12 ignores
   `npm_config_store_dir`) and `pnpm_config_verify_deps_before_run=false`, so `pnpm exec` never starts its
   own install. Found with `IMM_STACK_TRACE=1` (it prints a slow quiet command's output) and `MIX_DEBUG=1`.
8. **Overlap independent work.** `-add_auth` starts the UI install in the background as soon as
   `apps/package.json` is written (nothing later edits it) and waits for it at the end.
9. **What didn't help (kept for the next run):** `--config.verify-store-integrity=false` (8.6 → 7.8 s on
   Windows; integrity check kept); priming the store at `-install` with the post-init UI packages
   (`snapshot/prime_full`) did not shorten the per-project link of antd on Windows, which is NTFS
   hardlink/AV cost per file, not first-touch cost. `mix format --no-compile` changes nothing: the projects
   have no formatter plugins.
10. **Already in place (PNPM.md):** cached init output instead of running `mix phx.new`; store priming at
   `-install`; mtimes kept from the bundle; `--offline --config.minimum-release-age=0`; pinned toolchain
   first on `PATH`; no log reading pauses.
11. **robocopy for dependency trees on Windows.** The virus scanner holds up every file an unknown program
   writes. Copying `deps/` and `_build` (7,500 files) took the tool 35 s, one file at a time or 32 at once, and
   robocopy a few seconds.

## Where the remaining time goes

- **Windows `-add_auth` (15.8 s, over target):** linking the auth UI packages into the project (antd and
  icons: ~4,500 files, 8–11 s on NTFS) and `mix swagger.update`'s compile of the new auth app (7–10 s;
  its modules carry the project name, so the bundle can't ship them prebuilt). They run concurrently and
  contend for disk. Run one after the other they total ~13.6–14.6 s. Next ideas: a pnpm
  `package-import-method` that copies fewer files (or `node-linker=hoisted` for this workspace), or moving
  the antd dependency into the cached init workspace so `-init` links it once.

- `-add_auth` (7.7 s): `mix swagger.update` compile of the new auth app (3.1 s), final format pass
  (1.7 s), `mix deps.get` (1.2 s), batched mix.exs format (1.0 s), pnpm install (0.7 s).
- `-add_payments` (7.8 s): four `mix format` passes (~4.7 s), `mix deps.compile imm_dep_manager --force`
  (1.4 s), `mix deps.get` (0.9 s). Further gains would need fewer format passes, which means checking that
  the injector anchors match unformatted output.
