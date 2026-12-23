package addgraphql

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

func TestParseGraphqlArgs(t *testing.T) {
	cases := []struct {
		args []string
		apis []string
		port int
	}{
		{nil, []string{"web"}, 0},
		{[]string{"4010"}, []string{"web"}, 4010},
		{[]string{"web", "partner", "4010"}, []string{"web", "partner"}, 4010},
		{[]string{"4010", "Web,Partner", "web"}, []string{"web", "partner"}, 4010},
	}
	for _, c := range cases {
		apis, port, err := ParseGraphqlArgs(c.args)
		if err != nil || port != c.port || !reflect.DeepEqual(apis, c.apis) {
			t.Errorf("%v: %v %d %v", c.args, apis, port, err)
		}
	}
	if _, _, err := ParseGraphqlArgs([]string{"web", "80"}); err == nil || err.Error() != "Invalid port: 80. Port must be between 1024 and 65535." {
		t.Errorf("port out of range: %v", err)
	}
	if _, _, err := ParseGraphqlArgs([]string{"4010", "4011"}); err == nil || !strings.HasPrefix(err.Error(), usage[0]) {
		t.Errorf("two ports: %v", err)
	}
}

func TestResolveApis(t *testing.T) {
	a := appdata.AppData{AppNameSnake: "my_app", WebApiDirs: []string{"/x/apps/my_app_web", "/x/apps/my_app_partner", "/x/apps/my_app_graphql"}}
	got, err := ResolveApis(a, []string{"web", "my_app_partner"})
	if err != nil || !reflect.DeepEqual(got, []string{"web", "partner"}) {
		t.Fatalf("%v %v", got, err)
	}
	_, err = ResolveApis(a, []string{"web", "graphql", "nope"})
	if err == nil || err.Error() != "Unknown API: graphql, nope\nAPIs in this project: web, partner" {
		t.Fatalf("unknown: %v", err)
	}
}
