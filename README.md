# imm_stack_install

### 🌐 [immutablestack.com](https://immutablestack.com) · 📦 [Immutable Stack on GitHub](https://github.com/Macioa/ImmutableStack)

The installer for the [Immutable Stack](https://github.com/Macioa/ImmutableStack): an Elixir/Phoenix backend
with a React frontend, generated and extended from the command line. One command installs everything a
project needs (Erlang, Elixir, Node, pnpm and every package), so a new project starts in seconds with no
other setup. Docs and guides are on [immutablestack.com](https://immutablestack.com).

## Install

**Windows** (PowerShell):

```powershell
irm https://raw.githubusercontent.com/Macioa/imm_stack_install/main/install.ps1 | iex
```

**macOS / Linux**:

```sh
curl -fsSL https://raw.githubusercontent.com/Macioa/imm_stack_install/main/install.sh | sh
```

The script downloads the latest release for your platform, checks its SHA256, puts `imm_stack_install`
on your `PATH` and runs `imm_stack_install -install`. Running it again updates the binary.

`-install` opens a progress page in your browser. When it finishes without errors, the page shows a
success message and an **Optional** section; the terminal asks the same questions:

| Optional tool | What it does |
|---|---|
| Tools for mobile development | Downloads the mobile bundle (Expo / React Native packages) so `-add_mobile` installs from disk |
| Dev tools (Windows) | Downloads the dev kit, then shows one tile per app; click one to install it |
| Toolchain on PATH (Windows) | Adds the bundled `mix`, `node` and `pnpm` to the end of your user `PATH`, so tools you already have win |
| Clean up | Removes the dev kit downloads and install leftovers. Installed apps and the toolchain stay |

Press Enter in the terminal to skip them; run `imm_stack_install -install` again to get them later.

To use the bundled toolchain in a macOS or Linux shell, add this to its profile:

```sh
export PATH="$PATH:$(imm_stack_install -toolchain-path | paste -sd: -)"
```

If your own `mix` has no Hex yet, `-install` copies the bundled one to `~/.mix`, so `mix` never stops to ask for it.

### Install options

| Option | Effect |
|---|---|
| `imm_stack_install -install` | Download and install the toolchain bundle, set up coding agents, then offer the optional tools |
| `-install -force` | Reinstall even when the installed bundle is current |
| `-install -url <base url>` | Download bundles from another location (a mirror or a local `file:///` folder) |
| `-install -agents` | Only set up coding agents: Claude Code and Cursor (graphify, the `immutable` MCP server, AgentSync) |
| `imm_stack_install -devkit` | Download the dev kit and pick apps to install, in the terminal or on the page (Windows) |
| `-devkit -url <base url>` | Download the dev kit from another location |
| `-devkit -delete` | Remove the downloaded dev kit installers |

| Environment variable | Effect |
|---|---|
| `IMM_STACK_BIN_DIR` | Where the install script puts the binary (default `~/.local/bin`, or `%LOCALAPPDATA%\imm_stack_install\bin` on Windows) |
| `IMM_STACK_HOME` | Where the toolchain and packages live (default `~/.imm_stack_install`) |
| `IMM_STACK_BUNDLE_URL` | Default base URL for bundle downloads (same as `-url`) |
| `IMM_STACK_REPO` | The GitHub repo the install script downloads releases from |
| `IMM_STACK_NO_BROWSER` | Set to `1` to skip the browser progress page (it is skipped in CI) |
| `IMM_STACK_TRACE` | Set to `1` for detailed command output |
| `GH_TOKEN` | A GitHub token for the install script, if the repo is not public |

## Create a project

```sh
imm_stack_install -init my_app
```

| `-init` option | Effect |
|---|---|
| `-agents claude,cursor` | The coding agents to set up in the project (default `claude`) |
| `-quick` | Write the detailed log to a file instead of the terminal |

## Commands

Run `imm_stack_install` with no arguments to list them.

| Command | What it does |
|---|---|
| `-init <name>` | Create a project |
| `-gen_channel <name>` | Add a Phoenix channel |
| `-genfile <name>` | Create or update a generator file |
| `-gen <genfile path>` | Generate an entity from a generator file |
| `-gentemplate <name> <file>` | Make a string template from existing code |
| `-secure_genfile <name>` / `-secure_gen <path>` | Create and generate a secure (vault) entity; needs `-add_auth` |
| `-add_api <name> [port]` | Add a Phoenix web API app |
| `-add_ui <name>` | Add a React UI app |
| `-add_auth [port]` | Add the auth API, auth modules and sign in UI |
| `-add_db <name> [-time_series] [-vector]` | Add a database |
| `-add_queue <name> [-queue \| -pubsub \| -logstream]` | Add a queue, pub/sub topic or log stream |
| `-add_worker <name> [-queue <queue>] [-process_on lambda\|cloud_run -env <env>]` | Add a worker app |
| `-add_graphql [apis] [port]` | Add a GraphQL server (imm_ql) over the schemas the APIs use (default: web) |
| `-add_payments` | Add plans and checkout (Stripe, PayPal) |
| `-add_mobile [name]` | Add an Expo mobile app |
| `-release <env> [components] [android\|ios] [-cloud gcp\|aws\|azure]` | Write release dockerfiles (and terraform) |
| `-settings key: value \| -clear \| -print \| -get key` | Manage settings |
| `-links` | Quick links to common files and folders |
| `-delete_repos <app>` | Delete the app's GitHub repositories |
| `-mcp` | Run the Immutable MCP server (registered with your agents by `-install`) |
| `-toolchain-path` | Print the bundled toolchain folders, for `PATH` |
| `-help`, `--help`, `-h` | List the commands |
| `-version` | Print the version and the Immutable Stack commit it matches |

Project commands also take `-quick`.

## Learn more

- Website and docs: [immutablestack.com](https://immutablestack.com)
- The Immutable Stack: [github.com/Macioa/ImmutableStack](https://github.com/Macioa/ImmutableStack)
- Maintaining this installer: [UPDATING.md](UPDATING.md) and [RELEASING.md](RELEASING.md)
