package mcp

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/settings"
)

func TestToArgv(t *testing.T) {
	cases := map[string]struct {
		tool string
		in   Input
		want []string
	}{
		"addDb":             {"addDb", Input{"name": "events", "time_series": true}, []string{"-add_db", "events", "-time_series"}},
		"release":           {"release", Input{"env": "prod", "platform": "android"}, []string{"-release", "prod", "", "android"}},
		"init":              {"init", Input{"project_name": "p", "agents": []any{"claude", "cursor"}}, []string{"-init", "p", "-agents", "claude,cursor"}},
		"addGraphql":        {"addGraphql", Input{"apis": []any{"web", "partner"}, "port": float64(4005)}, []string{"-add_graphql", "web", "partner", "4005"}},
		"addGraphqlDefault": {"addGraphql", Input{}, []string{"-add_graphql"}},
		"addApi":            {"addApi", Input{"api_name": "pub", "port": float64(4001)}, []string{"-add_api", "pub", "4001"}},
	}
	for name, c := range cases {
		if got := ToArgv(c.tool, c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q want %q", name, got, c.want)
		}
	}
	if ToArgv("nope", nil) != nil {
		t.Error("unknown tool should be nil")
	}
}

func TestServe(t *testing.T) {
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"gen","arguments":{}}}
`)
	out := bytes.Buffer{}
	if err := Serve(in, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"serverInfo"`, `"name":"addPayments"`, `gen needs cwd`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s in %s", want, out.String())
		}
	}
}

func TestWorkerAndSettingsArgs(t *testing.T) {
	got := ToArgv("addWorker", Input{"worker_name": "order", "queue": "orders", "process_on": "lambda", "env": "prod"})
	if want := []string{"-add_worker", "order", "-queue", "orders", "-process_on", "lambda", "-env", "prod"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
	if got := ToArgv("settings", Input{"action": "clear"}); !reflect.DeepEqual(got, []string{"-settings", "-clear"}) {
		t.Fatalf("got %q", got)
	}
}

func TestGitTool(t *testing.T) {
	t.Setenv("IMM_STACK_HOME", t.TempDir())
	umbrella := t.TempDir()
	app := filepath.Join(umbrella, "apps", "x_web")
	_ = os.MkdirAll(app, 0o755)
	_ = os.WriteFile(filepath.Join(umbrella, "mix.exs"), nil, 0o644)
	if ProjectHome(app) != umbrella {
		t.Fatalf("home %s", ProjectHome(app))
	}
	if gitBin() != "git" {
		t.Fatal("no gitDom should run git")
	}
	res := gitTool(Input{"cwd": app, "args": []any{"init", "-q"}}, func(string) {})
	text := res["content"].([]map[string]any)[0]["text"].(string)
	if res["isError"] != false || !strings.HasPrefix(text, "$ git init -q   (in "+umbrella+")\nexit code: 0") {
		t.Fatalf("%v", res)
	}
	if _, err := os.Stat(filepath.Join(umbrella, ".git")); err != nil {
		t.Fatal("git should run from the umbrella root")
	}
	if r := gitTool(Input{"cwd": app}, func(string) {}); r["isError"] != true {
		t.Fatal("missing args")
	}
	_ = settings.Update(map[string]string{"gitDom": "github.com/o"})
	if gitBin() != "immgit" {
		t.Fatal("gitDom should run immgit")
	}
	_ = settings.Update(map[string]string{"gitDom": "false"})
	if gitBin() != "git" {
		t.Fatal("gitDom false should run git")
	}
}
