package mcp

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestToArgv(t *testing.T) {
	cases := map[string]struct {
		tool string
		in   Input
		want []string
	}{
		"addDb":   {"addDb", Input{"name": "events", "time_series": true}, []string{"-add_db", "events", "-time_series"}},
		"release": {"release", Input{"env": "prod", "platform": "android"}, []string{"-release", "prod", "", "android"}},
		"init":    {"init", Input{"project_name": "p", "agents": []any{"claude", "cursor"}}, []string{"-init", "p", "-agents", "claude,cursor"}},
		"addApi":  {"addApi", Input{"api_name": "pub", "port": float64(4001)}, []string{"-add_api", "pub", "4001"}},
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
