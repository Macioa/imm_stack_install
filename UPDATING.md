# Updating the port

`imm_stack_install` is a Go port of ImmutableStack's `beta` branch. `versions/port_main.json`
records the branch and commit the port matches, with every dependency version that commit
declares. Every re-port moves that commit forward (CLAUDE.md rule 9, "Versions").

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
| Post-init generators whose output depends on the live project (`-gen`, `-gen_channel`, `-genfile`, `-add_api`, `-gentemplate`) | Hand ports of the TS generators and injectors. Templates are copied verbatim into `.tmpl` files with `go run ./tools/tmplx`. | Port the TS diff (see below) |
| `-add_ui`, `-add_auth` new files | Not ported as code. They depend only on names, ports and secrets, so the bundler runs the real TS command on the sentinel project. With `-add_ui zqxuiname` and `-add_auth 47913`, it caches the files each one creates (`snapshot/gens/<db>/<cmd>`), plus the listed files it regenerates whole. | Rebuild the bundle. If a TS generator starts overwriting another existing file, add that file to the `overwrites` list in `tools/bundler/steps.go`. |
| `-add_ui`, `-add_auth` edits to existing files | Hand ports of their injectors (`internal/gen/ui`, `internal/gen/auth`, `internal/authui`), so they work on in-progress projects | Port the TS diff |
| `internal/fsgen`, `internal/injshared` | `generators/index.ts`, `injectors/index.ts`, `utils/format.ts`, `utils/edit_once.ts`, `utils/brackets.ts`, `utils/read_file.ts`; `injectors/shared/*` | Only when those change |
| `internal/flags`, `names`, `appdata`, `configpaths`, `gitrepo` | `utils/flags.ts`, `utils/comma_list.ts`, `utils/string.ts`, `readers/get_app_data.ts`, `utils/config_paths.ts`, `utils/git.ts` | Only when those change |

The Go code mirrors the TS file names: `generators/gen_channel/gen_phx_channel.ts` becomes
`internal/gen/channel/gen_phx_channel.go` and keeps the same function names, so a TS diff maps
to Go files one to one.

## Update process

1. **See what changed since the last port.**
   ```sh
   git -C <ImmutableStack> fetch origin beta
   C=$(jq -r .meta.commit versions/port_main.json)
   git -C <ImmutableStack> log --oneline $C..origin/beta
   git -C <ImmutableStack> diff --stat $C..origin/beta -- commands generators injectors composite readers utils scripts mcp
   ```
2. **Sort the changes.**
   - Init-only changes (`composite/init_*`, `generators/init_*`, `injectors/init_*`) need no Go change. Step 5 picks them up.
   - A new init flag goes into `internal/flags`. If its output differs from the base, add an overlay variant to `tools/bundler` and `internal/initproj`.
   - Generator and injector changes used by post-init commands: port the same diff into the matching Go file. Keep the template text byte-identical.
   - A new `commands/immutable_*.ts`: add a package, then a `Register` call in `internal/commands`. Add it to the checklist below.
   - `scripts/versions.sh` changes need no Go change. The bundler reads it; step 3 records it.
   - A change to `mcp/tools.json`: copy it to `internal/mcp/tools.json`, and port any `mcp/args.ts` change.
   - A change to `known_good/mix.lock` or `known_good/pnpm-lock.yaml`: copy it to `internal/knowngood/known_good/`.
3. **Update every version record of the port** (rule 9). This updates all dependencies, not just
   the commit:
   ```sh
   go run ./tools/versions port -src <ImmutableStack> -ref origin/beta
   ```
   It rewrites `versions/port_main.json` and `versions/port_expo.json`: commit, description, port date,
   toolchain pins, tools, hex and npm requirements. Review the diff and add by hand any pin the
   scanner missed (one written through a variable it doesn't know). Change `PNPM_VERSION` by hand
   when the bundled pnpm moves (and read PNPM.md). Set `IMMGIT_VERSION` by hand to the latest
   [ImmGit release](https://github.com/Macioa/ImmGit/releases) (`gh release list -R Macioa/ImmGit`).
4. **Verify the output.** Run `go test ./...`. Then compare against the TS tool: init a project with each tool and run the same command sequence. `git diff --no-index` between the two projects should show only timestamps.
   ```sh
   immutable -init cmp_ts -sqlite -cache && cd cmp_ts_umbrella && immutable -gen_channel room
   imm_stack_install -init cmp_go -sqlite && cd cmp_go_umbrella && imm_stack_install -gen_channel room
   ```
5. **Rebuild the bundles.** Before you do, read [PNPM.md](PNPM.md) if `pnpm_version` changed or anything touching pnpm, the store or the installer changed. After rebuilding, run its verification checklist on a fresh tool home. The second run of anything hides first-run problems.
   Every rebuild rewrites its platform's entry in `versions/bundle_main.json`; commit it (rule 9).
   Run the manual "Build bundle" workflow once per platform. It builds the TS tool at the new commit, runs init and uploads `imm_stack_bundle_<os>_<arch>.tar.gz` and its `.sha256` to the rolling `bundles` release, replacing the old asset with no git history. See [RELEASING.md](RELEASING.md). A local `go run ./tools/bundler -out dist` builds the same bundle on the matching OS.
6. **Commit**, using the message `Port ImmutableStack beta <short sha>`, with the `versions/` changes.

## Command checklist

Mark each command when its Go port matches the TS output for the `versions/port_main.json` commit.

| TS command | Go | Status |
|---|---|---|
| `-init` | `internal/initproj` (snapshot) | ported |
| `-settings` | `internal/cmd/settings` | ported |
| `-links` | `internal/cmd/links` | ported |
| `-delete_repos` | `internal/cmd/deleterepos` | ported |
| `-genfile` | `internal/cmd/genfile` | ported to a4a7c71 (genfile matches TS byte for byte, incl. `tenant:`) |
| `-gentemplate` | `internal/cmd/gentemplate` | ported to a4a7c71 (template text matches TS; log spacing differs) |
| `-gen_channel` | `internal/cmd/genchannel` | ported to a4a7c71 (all files match TS) |
| `-gen` | `internal/cmd/gen` | ported to a4a7c71 incl. `tenant`, live access tests, add_api request base (all generated files match TS for plain, tenant, live+array, add_api+add_db and add_api tenant entities; marker ids, migration timestamps and the history log aside) |
| `-add_api` | `internal/cmd/addapi` | ported to a4a7c71 incl. `sync_docker` (README apps row, component dockerfiles, compose files) and `add_auth_app_auth` when the project has auth (files match TS, random keys aside) |
| `-add_ui` | `internal/cmd/addui` | edits ported to 73df58e (page controller action above `serve_ui` with or without its older comment, `serve_ui` reading `<App>.Settings`, admin UI a| `-add_auth` | `internal/cmd/addauth` | injectors ported to 73df58e: email and API token blocks go after `<App>.Settings.load!` and read settings, SecurityEnv reads `<App>.Settings.all()`, the OAuth `keys.(:oauth)` runtime block is gone, the auth scheme goes into every add_api app's ApiSpec, Swagger routes use `ImmSpecNSwag.Spec` (unit tested, not compared with a TS run: the bundle predates 73df58e). `sync_graphql_auth` runs through the `auth.SyncGraphqlAuth` hook once add_graphql's port sets it. New files (admin page, password sign-in, response bodies) come from the bundle cache. Mobile wiring unit-untested |_db/release ports (components entry, prod/runtime auth config, imm_dep_manager tag). New files not compared: the bundle predates a4a7c71. Mobile wiring unit-untested |
| `-add_db` | `internal/cmd/adddb` | ported to a4a7c71 incl. `sync_docker` (files match TS, README and docker files included) |
| `-add_queue` | `internal/cmd/addqueue` | ported to a4a7c71 incl. `sync_docker` (files match TS, README and docker files included) |
| `-add_worker` | `internal/cmd/addworker` | ported to a4a7c71 incl. `-process_on`/`-env` and `sync_docker` (files match TS, README and docker files included) |
| `-add_graphql` | `internal/cmd/addgraphql`, `internal/gen/graphql` | ported to 73df58e (templates match the TS literals byte for byte; reader and injectors unit-tested on fixtures; not run end to end against a TS project) |
| `-add_payments` | `internal/cmd/addpayments` | ported to a4a7c71 (files match TS after a TS `-add_auth`, README and docker files included; migration timestamp and offline Hex resolution in `mix.lock` aside) |
| `-release` | `internal/cmd/release` | ported to a4a7c71 incl. process_on queues, per-cloud `main.tf` and `.auto.tfvars` (dockerfile, `main.tf` and tfvars match TS for all components, gcp, aws, azure and single components; `.immutable_history_*.json` nests its folder keys) |
| `-add_mobile` | `internal/cmd/addmobile` | ported to a4a7c71 (all add_mobile files match TS on a Postgres project; README app row and compose files come from `initdocker.SyncDocker`, the one `sync_docker` port; not rerun end to end since) |
| `-secure_genfile` | `internal/cmd/securegenfile` | ported (template matches TS byte for byte) |
| `-secure_gen` | `internal/cmd/securegen`, `internal/gen/securegen` | ported (2 kinds plus a rerun: all files match TS, vault keys, migration timestamps and history logs aside) |

## Intentional differences from the TS tool

- The port drops log reading pauses. The TS logger sleeps up to 4 s per message.
- Settings live in `~/.imm_stack_install/settings.json` with 0600 permissions. The TS tool's encryption key comes from its own JS bundle hashes, which don't exist in the port.
- Deps always come from the tool's own cache (`~/.imm_stack_install`), never `~/.immutable_dep_cache`. `-cache` and `-quick` are accepted for compatibility.
- The pinned toolchain comes first on `PATH` for every command the tool runs, in place of the mise shims.
- Cached output never shares secrets. The bundler records every `secret_key_base`, signing salt and key it finds. `-init`, `-add_ui` and `-add_auth` replace each one with a fresh random value of the same length and format.
- `-add_auth` gives cached migrations new timestamps (now, plus one second per migration) and keeps their order.
- `-toolchain-path` is new. It prints the bundled toolchain bin dirs, so CI or a shell can put `mix`, `node` and `pnpm` on `PATH`.
