# pnpm in the bundle: findings and rules

The bundle has to let `-init`, `-add_ui` and `-add_auth` install UI packages offline and fast. These findings come from pnpm 12.23.0 on Windows (December 2026). Check them again whenever `PNPM_VERSION` in `versions/port_main.json` changes. The verification checklist at the end shows how.

## Rules

| # | Rule | Where | Why |
|---|---|---|---|
| 1 | Ship pnpm's **standalone executable** from its GitHub release (`pnpm-<os>-<arch>`), never the npm package | `tools/bundler/trim.go` `installPnpm` | The npm package holds the same ~52 MB binary nine times (`pnpm`, `pnpx`, `pnx`, each as an exe, shell script and .ps1). It was 469 MB of the first bundle. |
| 2 | Put the folder that holds the executable on `PATH`. Never copy npm `.bin` shims | `home.Bins`, bundler `toolEnv` | Shims point at their package through relative paths. A copied shim fails with exit 127. |
| 3 | Fill the bundle's store with an explicit `--store-dir` install in every cached project, after the TS command runs | bundler `pnpmToStore` | The TS tool's own `pnpm install` uses pnpm's default store. Setting `npm_config_store_dir` is ignored by pnpm 12, which left the first bundle's store empty. |
| 4 | Every offline install goes through `home.PnpmInstall()`: `--offline --config.minimum-release-age=0 --store-dir <tool home> --cache-dir <tool home>` | `internal/home` | See "Lockfile supply-chain check" below. Never write a separate `pnpm install` command line in a command package. `-add_auth` had one that skipped the bundle's store. |
| 5 | `-install` primes the store with one throwaway offline install of the cached init project (`install.Prime`) | `internal/install/prime.go` | See "First install after `-install` is slow". |
| 6 | The installer restores each file's modified time from the bundle | `install.writeEntry`, bundler `pack` | pnpm compares store file times with when it last checked them. Keeping the bundled times avoids re-hashing, as long as they are never later than that check: tar keeps whole seconds and rounds to the nearest, so `pack` rounds down and `install.bundledTime` moves store files back one second (for bundles packed before that). Priming is what actually removed the slow first run. |
| 7 | pnpm's **full** metadata (`metadata-full`) stays out of the bundle; the **abbreviated** resolution metadata (`v12/metadata`) ships | `home.PnpmCache`, bundler `main.go` | With rule 4 an offline install needs no `metadata-full`. Post-init commands add packages to `package.json`, so the offline install re-resolves and needs abbreviated metadata for every package; the bundler fills it by re-resolving a lockfile- and `node_modules`-free copy of `apps/` (+3 MB). See [PERFORMANCE.md](PERFORMANCE.md). |

## Lockfile supply-chain check (`minimumReleaseAge`)

pnpm 12 checks every lockfile entry before installing. The check includes a minimum package age of 1440 minutes, so packages published in the last 24 hours are rejected. It needs each package's **full** registry metadata (`v12/metadata-full`, which includes publish times), and pnpm only gets that over the network.

- **Offline with an empty cache**, the install fails: `ERR_PNPM_NO_OFFLINE_META ... metadata-full/.../@babel/code-frame.jsonl`.
- **Offline with a partial cache**, pnpm fetches the missing metadata from the registry anyway. That was the hidden 28 s, and it still needs the network.
- **Shipping the cache doesn't fix it.** An online install fetches full metadata only for some entries (11 of 211 in one build, 64 in another) and records lockfiles it has already verified in `lockfile-verified.jsonl`. Clearing that record before installing didn't make pnpm fetch the rest.

The rule: the bundler's **online** install runs the check against the real registry. That's where it matters, because it fixes the versions every project gets. The offline installs from the bundle's store then pass `--config.minimum-release-age=0`. Every package they can install was already checked when the bundle was built.

## First install after `-install` is slow

After a fresh install, the first offline pnpm install took 15–28 s and later ones took 2–5 s, every time.

| Test | First pnpm install |
|---|---|
| Fresh install, nothing else | 15.7 s |
| Fresh install, every store file read once first (no pnpm) | 6.6 s |
| Second install (anything) | 2.5 s |

pnpm's timestamped log (`--reporter=ndjson`) showed two parts:

1. **About 6 s before pnpm's first log line, plus slower importing.** This is the first open of each of the ~18,500 newly written store files. Pre-reading the files with a plain file read removed most of it, so the cost isn't pnpm's.
2. **A 7.5 s pause** after `pnpm:lockfile-verification` reports `done`. On later runs it reports `cached` and the pause disappears. The result is stored in `lockfile-verified.jsonl` in the cache dir, and it carries over to new projects because the check doesn't depend on project names.

pnpm wrote nothing to the store during that first run: `index.db` was unchanged. Only `lockfile-verified.jsonl` and a `projects/` registration were written.

The rule: `-install` runs one throwaway offline install of the cached init project (rule 5). Both one-time costs land in `-install`, which already takes minutes, so the first `-init` is as fast as later ones.

Measured after the fix, on a fresh tool home: priming took 31 s of `-install`, and `pnpm install --offline` took 3.3 s in both the first and second `-init`.

## Windows layout notes

- The TS init creates junctions (for example `apps/<app>/lib/typescript/node_modules`). The snapshot walkers skip any entry that isn't a regular file or directory, along with excluded names (`node_modules`, `deps`, `_build`). Returning `SkipDir` for a junction would skip the rest of its parent folder.
- Git Bash finds a file named `pnpm` before `pnpm.exe`. A wrapper script named `pnpm` next to `pnpm.exe` calls itself forever. To trace pnpm, call a renamed copy of the exe.

## Verification checklist

Run this after any change to the bundle, `pnpm_version` or the install path. Use a fresh tool home every time, because the second run hides every first-run problem.

```sh
export IMM_STACK_HOME=<fresh dir>
imm_stack_install -install -url file://<repo>/dist   # ends with "Priming the package store... Ns"
imm_stack_install -init first                        # [time] pnpm install --offline: a few seconds
imm_stack_install -init second                       # about the same as first
```

- Check that the first `-init` is within a few seconds of the second. If it isn't, trace pnpm with `--reporter=ndjson` and look for the largest gap between timestamps.
- Check that nothing reaches the network. After the inits, `find <home>/pnpm_cache -path '*metadata*' -newer <install log>` must list nothing.
- Check that an offline install works with an empty cache dir: `pnpm install --offline --config.minimum-release-age=0 --cache-dir <empty dir> --store-dir <home>/pnpm_store` must exit 0.
- After upgrading pnpm, confirm `minimum-release-age` is still the setting name and that `ERR_PNPM_NO_OFFLINE_META` still means missing metadata.
