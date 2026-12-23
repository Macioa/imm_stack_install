package phoenix

// Ports generators/gen_phoenix/gen_tenant_runtime.ts, injectors/gen_phoenix/inject_tenant.ts and
// the edit_once and mainRepoFile helpers they use (utils/edit_once.ts, utils/db_names.ts).

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dlclark/regexp2"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/db"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// authWeb is AUTH_API.ApiNameCamel.
const authWeb = "AuthWeb"

const tenantCaller = "inject_tenant"

// mainRepoFile ports mainRepoFile: the main repo, in the main db app when there is one.
func mainRepoFile(a appdata.AppData) string {
	dir := a.LibDir
	if d := db.DbNames(a, a.AppNameSnake, nil).DbDir; fileExists(d) {
		dir = d
	}
	return filepath.Join(dir, "lib/"+a.AppNameSnake+"/repo.ex")
}

// editOnce ports edit_once: skipped when the marker is there already; an error when the anchor
// is missing. Like the TS, it writes the file as it is, without queuing a format.
func editOnce(file, marker string, anchor *regexp2.Regexp, replace func(match string) string) ([]string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	content := string(raw)
	if strings.Contains(content, marker) {
		return nil, nil
	}
	m, _ := anchor.FindStringMatch(content)
	if m == nil {
		return nil, fmt.Errorf("%s: could not find /%s/ in %s", tenantCaller, anchor.String(), file)
	}
	start, end := runeIndex(content, m.Index), runeIndex(content, m.Index+m.Length)
	out := content[:start] + replace(content[start:end]) + content[end:]
	return []string{file}, os.WriteFile(file, []byte(out), 0o644)
}

// runeIndex turns regexp2's rune offset into a byte offset.
func runeIndex(s string, runes int) int {
	i := 0
	for b := range s {
		if i == runes {
			return b
		}
		i++
	}
	return len(s)
}

func appVars(a appdata.AppData) tmpl.Vars {
	return tmpl.Vars{"AppNameCamel": a.AppNameCamel, "AppNameSnake": a.AppNameSnake, "auth": authWeb}
}

// GenTenantRuntime ports gen_tenant_runtime: the modules a project's first tenant entity needs,
// each written once.
func GenTenantRuntime(g genfile.Generator) (string, error) {
	a := g.App
	v := appVars(a)
	files := []struct{ dir, name, tmpl string }{
		{filepath.Join(a.LibDir, "lib/"+a.AppNameSnake), "tenancy.ex", "tenancy"},
		{filepath.Dir(mainRepoFile(a)), "tenant_required_error.ex", "tenant_error"},
		{filepath.Join(a.LibDir, "lib/mix/tasks"), a.AppNameSnake + ".purge_account.ex", "purge_task"},
		{filepath.Join(a.WebDir, "lib/"+a.AppNameSnake+"_web/controllers"), "tenancy_controller.ex", "tenancy_controller"},
		{filepath.Join(a.WebDir, "test/"+a.AppNameSnake+"_web"), "tenancy_test.exs", "tenancy_test"},
	}
	out := ""
	for _, f := range files {
		w, err := fsgen.GenerateOnce(f.dir, f.name, render(f.tmpl, v), "gen_tenant_runtime")
		if err != nil {
			return out, err
		}
		out += w
	}
	return out, nil
}

var (
	// Only the api pipeline: a live entity's sse pipeline has the auth plug too, and may come first
	tenantApiAuth   = fsgen.MustRe(`pipeline[ (]+:api\)? do\n(?:(?!\n  end)[\s\S])*?plug[ (]+AuthWeb\.Plugs\.ApiAuth\)?\n`, "")
	tenantApiScope  = fsgen.MustRe(`^  scope "\/api", [\w.]+ do\n\s*pipe_through[\s(]{1,3}:api\)?\n`, "m")
	tenantLastEnd   = fsgen.MustRe(`\nend\s*$`, "")
	tenantRouterUse = fsgen.MustRe(`^  use [\w.]+, :router\n`, "m")
)

// InjectAccountPlug ports inject_account_plug: the router's api pipeline reads the current account.
func InjectAccountPlug(router string, a appdata.AppData) ([]string, error) {
	return editOnce(router, authWeb+".Plugs.CurrentAccount", tenantApiAuth, func(auth string) string {
		return auth + "    plug(" + authWeb + ".Plugs.CurrentAccount, repo: " + a.AppNameCamel + ".Repo)\n"
	})
}

// InjectTenantError ports inject_tenant_error: the router answers a request with no account as 400 JSON.
func InjectTenantError(router string, a appdata.AppData) ([]string, error) {
	return editOnce(router, "TenantRequiredError", tenantRouterUse, func(use string) string {
		return use + render("tenant_error_handler", appVars(a))
	})
}

// InjectTenant ports inject_tenant: the repo limits tenant queries to the current account, the
// API pipeline reads it from the request, the routers answer a request with no account as 400
// JSON, and the main router gets the purge route (whichever API serves the entity).
func InjectTenant(g genfile.Generator) error {
	a, t := g.App, g.Target
	mainRouter := filepath.Join(a.WebDir, "lib/"+a.AppNameSnake+"_web/router.ex")
	apiRouter := filepath.Join(t.WebDir, "lib/"+t.WebLib+"/router.ex")
	v := appVars(a)
	accountPlug := func(router string) func() ([]string, error) {
		return func() ([]string, error) { return InjectAccountPlug(router, a) }
	}
	tenantError := func(router string) func() ([]string, error) {
		return func() ([]string, error) { return InjectTenantError(router, a) }
	}
	steps := []func() ([]string, error){
		func() ([]string, error) {
			return editOnce(mainRepoFile(a), "def put_account_id", tenantLastEnd, func(string) string {
				return "\n" + render("tenant_queries", v) + "end\n"
			})
		},
		accountPlug(mainRouter),
		accountPlug(apiRouter),
		tenantError(mainRouter),
		tenantError(apiRouter),
		func() ([]string, error) {
			return editOnce(mainRouter, "TenancyController", tenantApiScope, func(scope string) string {
				return scope + "    delete(\"/tenancy/:id\", TenancyController, :delete)\n"
			})
		},
	}
	for _, s := range steps {
		if _, err := s(); err != nil {
			return err
		}
	}
	return nil
}
