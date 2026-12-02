# Updating the port

`imm_stack_install` is a Go port of ImmutableStack's `beta` branch. `PORT_SOURCE` records
the branch and commit the port matches. Every re-port moves that commit forward.

## Requirements

To build the Go tool:

- Go 1.26+

To build a bundle, run on each target OS/arch (or on CI runners for them):

- Git, plus Git Bash on Windows
- Node 22+ and npm, to build the ImmutableStack TS tool
- mise, which installs the pinned Erlang, Elixir and Node from `versions.sh` into the bundle
- Network access to hex.pm, npm and GitHub

End users need only the release binary. `-install` downloads everything else.

## How the port is laid out

| Piece | What it ports | Re-port effort |
|---|---|---|
| `-init` | Not ported as code. The bundler runs the real TS init with the sentinel name `zqx_sentinel`, and the Go tool rewrites the cached copy (`internal/snapshot`). | Rebuild the bundle. No Go changes unless init gains a flag. |
| Post-init commands | Hand ports of `commands/*.ts` with their generators and injectors, one package per command under `internal/` | Port the TS diff (see below) |
| `internal/fsgen` | `generators/index.ts`, `injectors/index.ts`, `utils/format.ts` | Only when those change |
| `internal/flags`, `names`, `appdata` | `utils/flags.ts`, `utils/string.ts`, `readers/get_app_data.ts` | Only when those change |

The Go code mirrors the TS file names: `generators/gen_channel/gen_phx_channel.ts` becomes
`internal/gen/channel/gen_phx_channel.go` and keeps the same function names, so a TS diff maps
to Go files one to one.

## Update process

1. **See what changed since the last port.**
   ```sh
   git -C <ImmutableStack> fetch origin beta
   git -C <ImmutableStack> log --oneline <PORT_SOURCE commit>..origin/beta
   git -C <ImmutableStack> diff --stat <PORT_SOURCE commit>..origin/beta -- commands generators injectors composite readers utils
   ```
2. **Sort the changes.**
   - Init-only changes (`composite/init_*`, `generators/init_*`, `injectors/init_*`) need no Go change. Step 5 picks them up.
   - A new init flag goes into `internal/flags`. If its output differs from the base, add an overlay variant to `tools/bundler` and `internal/initproj`.
   - Generator and injector changes used by post-init commands: port the same diff into the matching Go file. Keep the template text byte-identical.
   - A new `commands/immutable_*.ts`: add a package, then a `Register` call in `internal/commands`. Add it to the checklist below.
   - `scripts/versions.sh` changes need no Go change. The bundler reads it.
3. **Update `PORT_SOURCE`** with the new `commit`, `subject` and `ported_at`.
4. **Verify the output.** Run `go test ./...`. Then compare against the TS tool: init a project with each tool and run the same command sequence. `git diff --no-index` between the two projects should show only timestamps.
   ```sh
   immutable -init cmp_ts -sqlite -cache && cd cmp_ts_umbrella && immutable -gen_channel room
   imm_stack_install -init cmp_go -sqlite && cd cmp_go_umbrella && imm_stack_install -gen_channel room
   ```
5. **Rebuild the bundles.** On each OS/arch, run `go run ./tools/bundler -out dist`. That builds the TS tool at the new commit, runs init and writes `dist/imm_stack_bundle_<os>_<arch>.tar.gz` and its `.sha256`.
6. **Commit**, using the message `Port ImmutableStack beta <short sha>`.

## Command checklist

Mark each command when its Go port matches the TS output for the `PORT_SOURCE` commit.

| TS command | Go | Status |
|---|---|---|
| `-init` | `internal/initproj` (snapshot) | ported |
| `-settings` | `internal/cmd/settings` | ported |
| `-links` | `internal/cmd/links` | ported |
| `-delete_repos` | `internal/cmd/deleterepos` | ported |
| `-genfile` | `internal/cmd/genfile` | ported (byte-identical) |
| `-gentemplate` | `internal/cmd/gentemplate` | ported |
| `-gen_channel` | `internal/cmd/genchannel` | ported (7/7 files match TS) |
| `-gen` | `internal/cmd/gen` | ported (14/14 files match TS, ids aside) |
| `-add_api` | `internal/cmd/addapi` | ported (21/21 files match TS, random keys aside) |
| `-add_ui` | `internal/cmd/addui` | see `git log` |
| `-add_auth` | `internal/cmd/addauth` | see `git log` |
| `-repair` | `internal/cmd/repair` | see `git log` |

## Intentional differences from the TS tool

- The port drops log reading pauses. The TS logger sleeps up to 4 s per message.
- Settings live in `~/.imm_stack_install/settings.json` with 0600 permissions. The TS tool's encryption key comes from its own JS bundle hashes, which don't exist in the port.
- Deps always come from the tool's own cache (`~/.imm_stack_install`), never `~/.immutable_dep_cache`. `-cache` and `-quick` are accepted for compatibility.
- The pinned toolchain comes first on `PATH` for every command the tool runs, in place of the mise shims.
