// Package commands is the command registry. Each entry ports one commands/immutable_*.ts.
// A new TS command gets a row here and a package under internal/ (see UPDATING.md).
package commands

import (
	"fmt"
	"github.com/Macioa/imm_stack_install/internal/progress"
	"github.com/Macioa/imm_stack_install/internal/tools"
	"sort"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/cmd/addapi"
	"github.com/Macioa/imm_stack_install/internal/cmd/addauth"
	"github.com/Macioa/imm_stack_install/internal/cmd/adddb"
	"github.com/Macioa/imm_stack_install/internal/cmd/addgraphql"
	"github.com/Macioa/imm_stack_install/internal/cmd/addmobile"
	"github.com/Macioa/imm_stack_install/internal/cmd/addpayments"
	"github.com/Macioa/imm_stack_install/internal/cmd/addqueue"
	"github.com/Macioa/imm_stack_install/internal/cmd/addui"
	"github.com/Macioa/imm_stack_install/internal/cmd/addworker"
	"github.com/Macioa/imm_stack_install/internal/cmd/deleterepos"
	"github.com/Macioa/imm_stack_install/internal/cmd/gen"
	"github.com/Macioa/imm_stack_install/internal/cmd/genchannel"
	"github.com/Macioa/imm_stack_install/internal/cmd/genfile"
	"github.com/Macioa/imm_stack_install/internal/cmd/gentemplate"
	"github.com/Macioa/imm_stack_install/internal/cmd/links"
	"github.com/Macioa/imm_stack_install/internal/cmd/release"
	"github.com/Macioa/imm_stack_install/internal/cmd/securegen"
	"github.com/Macioa/imm_stack_install/internal/cmd/securegenfile"
	"github.com/Macioa/imm_stack_install/internal/cmd/settings"
	"github.com/Macioa/imm_stack_install/internal/devkit"
	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/initproj"
	"github.com/Macioa/imm_stack_install/internal/install"
	"github.com/Macioa/imm_stack_install/internal/mcp"
)

// Version is set at release time with -ldflags.
var Version = "dev"

type command struct {
	usage string
	run   func(args []string) error
}

var registry = map[string]command{}

// Register is called from each command package's init via register.go.
func Register(flag, usage string, run func([]string) error) {
	registry[flag] = command{usage, run}
}

func init() {
	Register("-install", "-install [-force] [-url <bundle base url>] [-agents]   Download and unpack the toolchain bundle, then set up Claude Code / Cursor (graphify, MCP, AgentSync); -agents does only the agent setup", runInstall)
	Register("-init", "-init <project_name> [-sqlite] [-cache] [-quick] [-agents claude,cursor]   Initialize a new project", initproj.Run)
	Register("-genfile", "-genfile <name>   Create or update a generator file", genfile.Run)
	Register("-gentemplate", "-gentemplate <name> <filepath>   Create a string literal template from existing code", gentemplate.Run)
	Register("-secure_genfile", securegenfile.UsageLine, securegenfile.Run)
	Register("-secure_gen", securegen.UsageLine, securegen.Run)
	Register("-gen", "-gen <genfile path> [-quick]   Run generator with generator file", gen.Run)
	Register("-gen_channel", "-gen_channel <name> [-quick]   Create a channel", genchannel.Run)
	Register("-add_api", "-add_api <api_name> [port] [-quick]   Add a Phoenix web API app", addapi.Run)
	Register("-add_ui", "-add_ui <ui_name> [-quick]   Add a React UI app", addui.Run)
	Register("-add_auth", "-add_auth [port] [-quick]   Add the auth API, auth modules and sign in UI", addauth.Run)
	Register("-add_db", adddb.UsageLine, adddb.Run)
	Register("-add_queue", addqueue.UsageLine, addqueue.Run)
	Register("-add_worker", addworker.UsageLine, addworker.Run)
	Register("-add_graphql", addgraphql.UsageLine, addgraphql.Run)
	Register("-add_payments", "-add_payments [-quick]   Add plans and checkout (mishka_pay: Stripe, PayPal) per account; runs add_auth first if needed", addpayments.Run)
	Register("-add_mobile", "-add_mobile [name] [-quick]   Add an Expo mobile app (<app>_<name>_mobile), released alone for android or ios", addmobile.Run)
	Register("-release", "-release <env> [component,...] [android|ios] [-cloud gcp|aws|azure]   Write release dockerfile (+ terraform) for an env; never overwritten", release.Run)
	Register("-settings", "-settings key: value | -clear | -print | -get key   Manage settings", settings.Run)
	Register("-links", "-links   Quick links to common files and directories", links.Run)
	Register("-delete_repos", "-delete_repos <app_name>   Delete the app's GitHub repositories", deleterepos.Run)
	Register("-toolchain-path", "-toolchain-path   Print the bundled toolchain bin dirs, one per line (for PATH)", runToolchainPath)
	Register("-devkit", "-devkit [-url <bundle base url>] | -devkit -delete   Download all dev kit installers (Windows) at once, then install each one you pick, in the terminal or the browser page; -delete removes the downloads", devkit.Run)
	Register("-mcp", "-mcp   Run the Immutable MCP server on stdio (registered with agents by -install)", mcp.Run)
	Register("-help", "-help   Print this list (also --help and -h)", runHelp)
	Register("-version", "-version   Print version and ported ImmutableStack commit", runVersion)
}

var aliases = map[string]string{"--help": "-help", "-h": "-help"}

func Dispatch(flag string, args []string) error {
	if name, ok := aliases[flag]; ok {
		flag = name
	}
	c, ok := registry[flag]
	if !ok {
		return fmt.Errorf("unknown command %s\n\n%s", flag, Usage())
	}
	return c.run(args)
}

func Usage() string {
	keys := make([]string, 0, len(registry))
	for k := range registry {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b := strings.Builder{}
	b.WriteString("Usage:\n")
	for _, k := range keys {
		b.WriteString("  imm_stack_install " + registry[k].usage + "\n")
	}
	return b.String()
}

func runInstall(args []string) error {
	o := install.Opts{}
	for i, a := range args {
		switch a {
		case "-force":
			o.Force = true
		case "-agents":
			o.AgentsOnly = true
		case "-url":
			if i+1 < len(args) {
				o.BaseURL = args[i+1]
			}
		}
	}
	if err := install.Run(o); err != nil || o.AgentsOnly {
		return err
	}
	base := o.BaseURL
	if base == "" {
		base = install.BaseURL()
	}
	progress.Success()
	tools.Offer(strings.TrimRight(base, "/"))
	progress.Complete(nil)
	return nil
}

func runToolchainPath([]string) error {
	fmt.Println(strings.Join(home.Bins(), string(rune(10))))
	return nil
}

// PortCommit is set at release time from versions/port_main.json with -ldflags.
var PortCommit = "see versions/port_main.json"

func runHelp([]string) error {
	fmt.Print(Usage())
	return nil
}

func runVersion([]string) error {
	fmt.Printf("imm_stack_install %s (ImmutableStack beta %s)\n", Version, PortCommit)
	return nil
}
