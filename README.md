# imm_stack_install

This is a Go port and installer for the [Immutable Stack](https://github.com/Macioa/ImmutableStack), tracking the `beta` branch at the commit in `PORT_SOURCE`.

- `-install` streams a prebuilt bundle into `~/.imm_stack_install`, showing a progress bar. The bundle holds Erlang, Elixir, Node, pnpm, agentsync, hex/mix deps, prebuilt dep beams, the pnpm store and the cached init output.
- `-init` copies the cached init output and rewrites the project name and paths in it. It takes the same flags as `immutable -init`. Deps come from the cache, so nothing compiles or downloads.
- The post-init commands are Go ports. They read and modify a live Phoenix app, so they still work after you have written your own code.

Run `imm_stack_install` with no arguments to list the commands.

- Updating the port: see [UPDATING.md](UPDATING.md)
- Releasing: see [RELEASING.md](RELEASING.md)
