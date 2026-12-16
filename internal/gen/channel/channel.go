// Package channel ports generators/gen_channel and injectors/gen_channel.
package channel

import (
	"embed"
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/db"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

//go:embed templates/*.tmpl
var templates embed.FS

func render(name string, vars tmpl.Vars) string {
	raw, err := templates.ReadFile("templates/" + name + ".tmpl")
	if err != nil {
		panic(err)
	}
	return tmpl.Must(string(raw), vars)
}

func vars(n names.Names, a appdata.AppData) tmpl.Vars {
	return tmpl.Merge(tmpl.FromNames(n), tmpl.FromApp(a))
}

func GenDemoComponent(n names.Names, a appdata.AppData) (string, error) {
	return fsgen.Generate(filepath.Join(a.LibDir, "lib/typescript/components"), n.SingleUpperCamel+"Channel.tsx",
		render("gen_demo_component", vars(n, a)), "gen_channel_demo_component")
}

// GenPhxChannel ports gen_phx_channel: with a tenant repo, joining limits the channel's queries
// to the socket's account.
func GenPhxChannel(n names.Names, a appdata.AppData) (string, error) {
	joined, joinAccount := "{:ok, socket}", ""
	if db.HasTenantRepo(a) {
		joined, joinAccount = "join_account(socket)", render("join_account", tmpl.FromApp(a))
	}
	v := tmpl.Merge(vars(n, a), tmpl.Vars{"joined": joined, "joinAccount": joinAccount})
	return fsgen.Generate(filepath.Join(a.WebDir, "lib/channels"), n.SingleSnake+"_channel.ex",
		render("gen_phx_channel", v), "gen_phx_channel")
}

func GenPhxChannelCase(a appdata.AppData) (string, error) {
	return fsgen.Generate(filepath.Join(a.WebDir, "test/support"), "channel_case.ex",
		render("gen_phx_channel_case", tmpl.FromApp(a)), "gen_phx_channel_case")
}

func GenPhxChannelClusterTest(n names.Names, a appdata.AppData) (string, error) {
	return fsgen.Generate(filepath.Join(a.WebDir, "test/channels"), n.SingleSnake+"_channel_cluster_test.exs",
		render("gen_phx_channel_cluster_test", vars(n, a)), "gen_phx_channel_cluster_test")
}

func GenPhxChannelTest(n names.Names, a appdata.AppData) (string, error) {
	return fsgen.Generate(filepath.Join(a.WebDir, "test/channels"), n.SingleSnake+"_channel_test.exs",
		render("gen_phx_channel_test", vars(n, a)), "gen_phx_channel_test")
}

func GenReactChannel(n names.Names, a appdata.AppData) (string, error) {
	return fsgen.Generate(filepath.Join(a.LibDir, "lib/typescript/requests"), n.SingleUpperCamel+"Channel.ts",
		render("gen_react_channel", vars(n, a)), "gen_react_channel")
}

// InjectChannelToSocket ports inject_channel_to_socket.ts.
func InjectChannelToSocket(n names.Names, a appdata.AppData) (string, error) {
	content := "\nchannel \"" + n.SingleSnake + ":*\", " + a.AppNameCamel + "Web." + n.SingleUpperCamel + "Channel\n"
	return fsgen.Inject(filepath.Join(a.WebDir, "lib/channels/user_socket.ex"), []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `use\sPhoenix.Socket`, Flags: "gm", Content: content},
	}, fsgen.InjectOpts{Caller: "inject_channel_to_socket"})
}
