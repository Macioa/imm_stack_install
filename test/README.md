# End-to-end tests

ImmutableStack's two suites, copied whole and driven by this repo: they build this checkout's
`imm_stack_install`, run its `-install` and its commands, and check the project they make.

| Suite | Run | What it covers |
|---|---|---|
| Smaller | `node test/run.mjs` | A SQLite sample with entities, auth, OAuth, access, queues and workers, checked in a browser. Runs on each pull request to `main` (Windows and Linux); its report and screenshots are posted as a comment |
| Local | `node test/local.mjs` | Postgres, TimescaleDB, Kafka, a cluster, mobile, Infisical, payments, Docker images, and releases deployed to emulators of AWS, GCP and Azure ([cloud/README.md](cloud/README.md)). About 2 hours, on your computer |

Both need Node 22 or newer, Go and git. The local suite also needs Postgres with pgvector, Docker, Elixir and
the AWS CLI. `node test/post.mjs` posts the last local run to this branch's pull request and
finishes its "Local suite" check.

Reports, screenshots and logs go to `test/output`. The bundle is installed once into
`test/.work/bundle` and shared by both suites; your own `~/.imm_stack_install` is not used. To test
another bundle, set `IMM_STACK_BUNDLE_URL`, for example to `file:///C:/repo/dist`.

## Differences from ImmutableStack's copy

Re-copy `test/` and `.github/workflows/e2e.yml` with each port, then keep these:

- `lib/tool.mjs` builds the Go binary, and `lib/bundle.mjs` runs `-install` in place of downloading and
  unpacking the bundle itself.
- `lib/exec.mjs` and `lib/paths.mjs` point `IMM_STACK_HOME` and pnpm's store at `test/.work/bundle`.
- `lib/commands.mjs` names the commands `imm_stack_install`, reads its `[time]` line, and removes the old
  sample's folder, which `-init` needs.
- `lib/browser.mjs` waits for the sign-in dialog to finish opening before it clicks.
- `cloud/lib/sample.mjs` builds and runs the same binary.
- The workflow sets up Go and leaves out macOS, whose bundle is stale.
