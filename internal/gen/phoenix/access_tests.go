package phoenix

// Ports generators/gen_phoenix/gen_phx_live/access_tests.ts: an entity's access tests when its
// live stream has auth_tags. The stream and, with an http_controller, the API go through the same
// RequireAccess check; no-database tests (401) and :db tests (403, then through) are separate files.

import (
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

func accessPaths(g genfile.Generator) []string {
	all := []string{"/sse/" + g.Name.SingleSnake}
	if g.Generate.HttpController != nil {
		all = append(all, "/api/"+g.Name.SingleSnake)
	}
	return all
}

func accessList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = jsonString(item)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// GenPhxLiveAccessTests ports gen_phx_live_access_tests.
func GenPhxLiveAccessTests(g genfile.Generator) (string, error) {
	if g.Generate.Live == nil || len(g.Generate.Live.AuthTags) == 0 {
		return "", nil
	}
	t, n := g.Target, g.Name
	tag, all := g.Generate.Live.AuthTags[0], accessPaths(g)
	apiTest := ""
	if len(all) > 1 {
		apiTest = render("access_api_test", tmpl.Vars{"api": all[1]})
	}
	v := tmpl.Vars{
		"WebModule":        t.WebModule,
		"singleUpperCamel": n.SingleUpperCamel,
		"list(all)":        accessList(all),
		"tag":              tag,
		"Auth":             authWeb,
		"AuthRepo":         g.App.AuthRepo,
		"apiTest":          apiTest,
		"sse":              all[0],
	}
	webDir := t.WebDir
	if webDir == "" {
		webDir = "."
	}
	dir := filepath.Join(webDir, "test/"+t.WebLib+"/access")
	a, err := fsgen.Generate(dir, n.SingleSnake+"_access_test.exs", render("access_test", v), "gen_phx_live_access_tests")
	if err != nil {
		return a, err
	}
	b, err := fsgen.Generate(dir, n.SingleSnake+"_access_db_test.exs", render("access_db_test", v), "gen_phx_live_access_tests")
	return a + b, err
}
