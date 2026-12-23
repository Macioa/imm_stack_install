package graphql

// Ports injectors/add_graphql/index.ts: wires the GraphQL server's app: its route, supervisor child
// and deps, then the APIs it covers with the repos and access rules of their entities. Every edit is
// made once, so lists and rules someone changed stay as they are.

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/db"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/phoenix"
	"github.com/Macioa/imm_stack_install/internal/injshared"
	"github.com/Macioa/imm_stack_install/internal/textutil"
)

const caller = "inject_graphql"

var (
	apisRe      = fsgen.MustRe(`(\bapis: \[)([^\]]*)(\])`, "")
	reposRe     = fsgen.MustRe(`(\brepos: \[)([^\]]*)(\])`, "")
	reposLineRe = fsgen.MustRe(`(\n\s*)(repos: \[[^\]]*\],)`, "")
	rulesRe     = fsgen.MustRe(`(@access %\{)([^}]*)(\})`, "")
	noAuthRe    = fsgen.MustRe(`\bauth: false\b`, "")
)

func injectGraphqlRoute(a appdata.AppData) error {
	_, err := fsgen.EditOnce(appdata.GraphqlNames(a).GraphqlRouter, "ImmQL.Plug", injshared.ApiScope, injshared.ApiScopeFlags, func(scope string) string {
		return "  scope \"/graphql\" do\n    pipe_through(:api)\n    forward(\"/\", ImmQL.Plug, GraphqlWeb.GraphQL)\n  end\n\n" + scope
	}, caller)
	return err
}

func injectGraphqlChild(a appdata.AppData) error {
	_, err := injshared.RewriteFile(filepath.Join(appdata.GraphqlNames(a).GraphqlLib, "application.ex"), injshared.WithChild("GraphqlWeb.GraphQL"), caller)
	return err
}

func injectGraphqlDep(a appdata.AppData, dep string) error {
	_, err := injshared.RewriteFile(filepath.Join(appdata.GraphqlNames(a).GraphqlDir, "mix.exs"), injshared.WithMixDep(dep), caller)
	return err
}

// InjectGraphqlServer ports inject_graphql_server: the route, the supervisor child, which builds the
// schema at boot, and the imm_ql dep.
func InjectGraphqlServer(a appdata.AppData) error {
	if err := injectGraphqlRoute(a); err != nil {
		return err
	}
	if err := injectGraphqlChild(a); err != nil {
		return err
	}
	return injectGraphqlDep(a, components.ImmLibDep("imm_ql"))
}

func editGraphql(a appdata.AppData, edits []injshared.Edit) error {
	_, err := injshared.RewriteFile(appdata.GraphqlNames(a).GraphqlFile, injshared.ApplyEdits(edits), caller)
	return err
}

func repoEdit(a appdata.AppData, name, repo string) []injshared.Edit {
	if repo == "" {
		return nil
	}
	return []injshared.Edit{injshared.WithListEntry(appdata.GraphqlNames(a).GraphqlFile, reposRe, name, "{"+name+", "+repo+"}")}
}

// embedTypeEdit: an embedded field is read as the text it was made from.
func embedTypeEdit(content string) string {
	if strings.Contains(content, "ImmEmbed.Type") {
		return content
	}
	return fsgen.JSReplace(reposLineRe, "", content, "$1$2$1types: %{ImmEmbed.Type => :string},")
}

func entityEdits(a appdata.AppData, e GraphqlEntity) []injshared.Edit {
	edits := repoEdit(a, e.Schema, e.Repo)
	if e.Embedded {
		edits = append(edits, embedTypeEdit)
	}
	return edits
}

func apiEdits(a appdata.AppData, api string) []injshared.Edit {
	app := ":" + apiAppName(a, api)
	edits := []injshared.Edit{injshared.WithListEntry(appdata.GraphqlNames(a).GraphqlFile, apisRe, app, app)}
	if HasOwnSchemas(a, api) {
		edits = append(edits, repoEdit(a, app, GetOwnRepo(a, api))...)
	}
	return edits
}

// injectGraphqlRules: the rules of REST for the entities, in the server's access rules.
func injectGraphqlRules(a appdata.AppData, entities []GraphqlEntity) error {
	file, edits := appdata.GraphqlNames(a).GraphqlAuthFile, []injshared.Edit{}
	for _, e := range entities {
		if e.Rule != "" {
			edits = append(edits, injshared.WithListEntry(file, rulesRe, e.Schema, e.Schema+" => "+e.Rule))
		}
	}
	_, err := injshared.RewriteFile(file, injshared.ApplyEdits(edits), caller)
	return err
}

// injectGraphqlAccount: once a tenant entity exists, the router reads the account and answers a
// request without one as 400.
func injectGraphqlAccount(a appdata.AppData) error {
	if !db.HasTenantRepo(a) {
		return nil
	}
	router := appdata.GraphqlNames(a).GraphqlRouter
	if _, err := phoenix.InjectAccountPlug(router, a); err != nil {
		return err
	}
	_, err := phoenix.InjectTenantError(router, a)
	return err
}

func usesAccessRules(a appdata.AppData) bool {
	return strings.Contains(fsgen.ReadIfExists(appdata.GraphqlNames(a).GraphqlFile), "auth: GraphqlWeb.GraphQL.Auth")
}

// injectGraphqlEntities: the repos, access rules and current account the entities need.
func injectGraphqlEntities(a appdata.AppData, entities []GraphqlEntity) error {
	edits := []injshared.Edit{}
	for _, e := range entities {
		edits = append(edits, entityEdits(a, e)...)
	}
	if err := editGraphql(a, edits); err != nil {
		return err
	}
	if usesAccessRules(a) {
		if err := injectGraphqlRules(a, entities); err != nil {
			return err
		}
	}
	return injectGraphqlAccount(a)
}

func injectOwnSchemasDep(a appdata.AppData, api string) error {
	if !HasOwnSchemas(a, api) {
		return nil
	}
	return injectGraphqlDep(a, "{:"+apiAppName(a, api)+", in_umbrella: true}")
}

func entitiesOf(a appdata.AppData, apis []string) []GraphqlEntity {
	out := []GraphqlEntity{}
	for _, api := range apis {
		out = append(out, GetGraphqlEntities(a, api)...)
	}
	return out
}

// CoverApis ports cover_apis: adds APIs to the server, with the repos and access rules of their entities.
func CoverApis(a appdata.AppData, apis []string) error {
	edits := []injshared.Edit{}
	for _, api := range apis {
		if err := injectOwnSchemasDep(a, api); err != nil {
			return err
		}
	}
	for _, api := range apis {
		edits = append(edits, apiEdits(a, api)...)
	}
	if err := editGraphql(a, edits); err != nil {
		return err
	}
	return injectGraphqlEntities(a, entitiesOf(a, apis))
}

// CoveredApis ports covered_apis: the covered APIs by their add_api name.
func CoveredApis(a appdata.AppData) []string {
	list, out := "", []string{}
	if m, _ := apisRe.FindStringMatch(fsgen.ReadIfExists(appdata.GraphqlNames(a).GraphqlFile)); m != nil {
		list = m.GroupByNumber(2).String()
	}
	for _, app := range textutil.CommaList(list) {
		out = append(out, strings.Replace(app, ":"+a.AppNameSnake+"_", "", 1))
	}
	return out
}

// InjectGraphqlAuth ports inject_graphql_auth: turns on the access rules, with those of every
// covered API. Until then anyone can read.
func InjectGraphqlAuth(a appdata.AppData) error {
	if _, err := GenGraphqlAuth(a); err != nil {
		return err
	}
	used := func(content string) string {
		return fsgen.JSReplace(noAuthRe, "", content, "auth: GraphqlWeb.GraphQL.Auth")
	}
	if err := editGraphql(a, []injshared.Edit{used}); err != nil {
		return err
	}
	if _, err := injshared.RewriteIfExists(appdata.GraphqlNames(a).GraphqlTestFile, WithSignedOutTest, caller); err != nil {
		return err
	}
	return injectGraphqlEntities(a, entitiesOf(a, CoveredApis(a)))
}

// SyncGraphqlAuth ports sync_graphql_auth, for add_auth: a server made before the project had auth
// gets its access rules.
func SyncGraphqlAuth(a appdata.AppData) error {
	if !appdata.HasGraphql(a) || !appdata.HasAuthApp(a) {
		return nil
	}
	return InjectGraphqlAuth(a)
}

// SyncGraphqlEntity ports sync_graphql_entity, for gen: ImmQL finds a new entity of a covered API by
// itself, and this gives it its repo and rule.
func SyncGraphqlEntity(a appdata.AppData, api, schema string) error {
	if !appdata.HasGraphql(a) || !slices.Contains(CoveredApis(a), api) {
		return nil
	}
	entities := slices.DeleteFunc(GetGraphqlEntities(a, api), func(e GraphqlEntity) bool { return e.Schema != schema })
	return injectGraphqlEntities(a, entities)
}
