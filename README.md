# imm_stack_install

This is a Go port and installer for the [Immutable Stack](https://github.com/Macioa/ImmutableStack), tracking the `beta` branch at the commit in `versions/port_main.json`.

## Install

One command installs the tool and runs `-install`. No Go or other toolchain is needed: it
downloads the prebuilt binary for your platform, checks its SHA256, puts it on `PATH` and
streams the bundle. Running it again replaces the binary and leaves `PATH` as it is.

macOS / Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/Macioa/imm_stack_install/main/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/Macioa/imm_stack_install/main/install.ps1 | iex
```

Then create a project:

```sh
imm_stack_install -init my_app -sqlite
```

## What it does

- `-install` streams a prebuilt bundle into `~/.imm_stack_install`, showing a progress bar. The bundle holds Erlang, Elixir, Node, pnpm, agentsync, immgit, hex/mix deps, prebuilt dep beams, the pnpm store and the cached init output. `-install` also copies `immgit` next to the `imm_stack_install` binary, so it is on PATH.
- `-init` copies the cached init output and rewrites the project name and paths in it. It takes the same flags as `immutable -init`. Deps come from the cache, so nothing compiles or downloads.
- The post-init commands are Go ports. They read and modify a live Phoenix app, so they still work after you have written your own code.

Run `imm_stack_install` with no arguments to list the commands.

- Updating the port: see [UPDATING.md](UPDATING.md)
- Releasing: see [RELEASING.md](RELEASING.md)
