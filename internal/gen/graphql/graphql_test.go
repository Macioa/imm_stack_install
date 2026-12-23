package graphql

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
)

func write(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, file string) string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// golden: the TS template literal rendered by a JS engine for MyApp (testdata/*.golden).
func golden(t *testing.T, name string) string {
	t.Helper()
	return strings.ReplaceAll(read(t, filepath.Join("testdata", name+".golden")), "\r\n", "\n")
}

func controller(module, entity, indexAuth, showAuth string, aliasSchema bool) string {
	alias := ""
	if aliasSchema {
		alias = "  alias MyApp." + entity + "\n"
	}
	return "defmodule " + module + "." + entity + "Controller do\n  alias MyApp.Utils.Paginate\n  alias MyApp." + entity + "Context\n" + alias +
		"\n  @auth " + indexAuth + "\n  def index(conn, params) do\n    conn\n  end\n\n  @auth " + showAuth + "\n  def show(conn, %{\"id\" => id}) do\n    conn\n  end\nend\n"
}

const graphqlRouter = `defmodule GraphqlWeb.Router do
  @moduledoc """
      scope "/api", GraphqlWeb do
        pipe_through(:api)
      end
  """
  use GraphqlWeb, :router

  pipeline :api do
    plug(:accepts, ["json"])
    plug(AuthWeb.Plugs.ApiAuth)
  end

  scope "/api", GraphqlWeb do
    pipe_through(:api)
  end
end
`

const graphqlApplication = "  def start(_type, _args) do\n    children =\n      [\n        GraphqlWeb.Telemetry,\n        GraphqlWeb.Endpoint\n      ]\n  end\n"

const graphqlMix = "  defp deps do\n    [\n      {:jason, \"~> 1.2\"}\n    ]\n  end\n"

// project: an umbrella with the web API (three generated entities and one alias-less controller),
// a billing API with schemas of its own and a database, and the add_api files of the GraphQL app.
func project(t *testing.T) appdata.AppData {
	t.Helper()
	apps := filepath.Join(t.TempDir(), "apps")
	web, billing, gql := filepath.Join(apps, "my_app_web"), filepath.Join(apps, "my_app_billing"), filepath.Join(apps, "my_app_graphql")
	for _, dir := range []string{web, billing, gql} {
		write(t, filepath.Join(dir, "mix.exs"), graphqlMix)
		write(t, filepath.Join(dir, "lib", filepath.Base(dir), "router.ex"), graphqlRouter)
	}
	controllers := filepath.Join(web, "lib/my_app_web/controllers")
	write(t, filepath.Join(controllers, "report_controller.ex"), controller("MyAppWeb", "Report", "access: [:reports]", "access: [:reports]", true))
	write(t, filepath.Join(controllers, "metric_controller.ex"), controller("MyAppWeb", "Metric", ":public", ":public", true))
	write(t, filepath.Join(controllers, "draft_controller.ex"), controller("MyAppWeb", "Draft", ":user", "access: [:drafts]", true))
	write(t, filepath.Join(controllers, "audit_controller.ex"), controller("MyAppWeb", "Audit", ":user", ":user", false))
	lib := filepath.Join(apps, "my_app", "lib")
	write(t, filepath.Join(lib, "report_context.ex"), "  alias MyApp.Repo, as: Repo\n")
	write(t, filepath.Join(lib, "metric_context.ex"), "  alias MyApp.StatsRepo, as: Repo\n")
	write(t, filepath.Join(lib, "my_app/metric.ex"), "  use ImmEmbed.Schema\n")
	write(t, filepath.Join(billing, "lib/my_app_billing/plan.ex"), "  use Ecto.Schema\n\n  schema \"plans\" do\n  end\n")
	write(t, filepath.Join(apps, "my_app_billing_db", "mix.exs"), "")
	write(t, filepath.Join(gql, "lib/my_app_graphql/application.ex"), graphqlApplication)
	return appdata.FromCamel("MyApp", filepath.Dir(apps), "sqlite")
}

func TestGoldenTemplates(t *testing.T) {
	a := appdata.FromCamel("MyApp", t.TempDir(), "sqlite")
	cases := map[string]string{"graphql.ex": moduleContent(a), "auth.ex": authContent(a), "graphql_test.exs": testContent(a)}
	write(t, filepath.Join(a.AuthAppDir, "mix.exs"), "")
	cases["graphql_test_auth.exs"] = testContent(a)
	for name, got := range cases {
		if want := golden(t, name); got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", name, got, want)
		}
	}
	if got := WithSignedOutTest(golden(t, "graphql_test.exs")); got != golden(t, "graphql_test_auth.exs") {
		t.Errorf("with_signed_out_test:\n%s", got)
	}
	if signedOut := golden(t, "graphql_test_auth.exs"); WithSignedOutTest(signedOut) != signedOut {
		t.Error("with_signed_out_test changed a test that has it")
	}
}

func TestReader(t *testing.T) {
	a := project(t)
	got := GetApiNames(a)
	slices.Sort(got)
	if !reflect.DeepEqual(got, []string{"billing", "web"}) {
		t.Fatalf("api names: %v", got)
	}
	want := []GraphqlEntity{
		{Schema: "MyApp.Draft"},
		{Schema: "MyApp.Metric", Rule: ":user", Repo: "MyApp.StatsRepo", Embedded: true},
		{Schema: "MyApp.Report", Rule: "[access: [:reports]]"},
	}
	if got := GetGraphqlEntities(a, "web"); !reflect.DeepEqual(got, want) {
		t.Fatalf("entities: %+v", got)
	}
	if got := GetGraphqlEntities(a, "billing"); len(got) != 0 {
		t.Fatalf("billing entities: %+v", got)
	}
	if !HasOwnSchemas(a, "billing") || HasOwnSchemas(a, "web") {
		t.Fatal("own schemas")
	}
	if GetOwnRepo(a, "billing") != "MyApp.BillingRepo" || GetOwnRepo(a, "web") != "" {
		t.Fatalf("own repo: %q %q", GetOwnRepo(a, "billing"), GetOwnRepo(a, "web"))
	}
}

func TestRuleOf(t *testing.T) {
	cases := map[string]string{
		":user":                        ":user",
		":public":                      ":user",
		"access: [:reports, :\"a b\"]": "[access: [:reports, :\"a b\"]]",
		"access: [:reports, \"a b\"]":  "",
		"access: [:reports], owner: [account: :current]": "[access: [:reports], owner: [account: :current]]",
		"owner: [user: :current]":                        "",
		"false":                                          "",
	}
	for auth, want := range cases {
		if got := ruleOf(controller("W", "Note", auth, auth, true)); got != want {
			t.Errorf("%s: got %q want %q", auth, got, want)
		}
	}
	if got := ruleOf("  def index(conn, params) do\n"); got != "" {
		t.Errorf("no @auth: %q", got)
	}
}

func TestInjectors(t *testing.T) {
	a := project(t)
	n := appdata.GraphqlNames(a)
	if _, err := GenGraphqlModule(a); err != nil {
		t.Fatal(err)
	}
	if _, err := GenGraphqlTest(a); err != nil {
		t.Fatal(err)
	}
	if err := InjectGraphqlServer(a); err != nil {
		t.Fatal(err)
	}
	if err := CoverApis(a, []string{"web", "billing"}); err != nil {
		t.Fatal(err)
	}

	covered := strings.NewReplacer(
		"apis: [],", "apis: [:my_app_web, :my_app_billing],",
		"repos: [],", "repos: [{:my_app_billing, MyApp.BillingRepo}, {MyApp.Metric, MyApp.StatsRepo}],\n    types: %{ImmEmbed.Type => :string},",
	).Replace(golden(t, "graphql.ex"))
	if got := read(t, n.GraphqlFile); got != covered {
		t.Fatalf("graphql.ex:\n%s", got)
	}
	route := "  scope \"/graphql\" do\n    pipe_through(:api)\n    forward(\"/\", ImmQL.Plug, GraphqlWeb.GraphQL)\n  end\n\n  scope \"/api\", GraphqlWeb do\n    pipe_through(:api)\n  end\nend\n"
	if got := read(t, n.GraphqlRouter); got != strings.Replace(graphqlRouter, "  scope \"/api\", GraphqlWeb do\n    pipe_through(:api)\n  end\nend\n", route, 1) {
		t.Fatalf("router:\n%s", got)
	}
	if got := read(t, filepath.Join(n.GraphqlLib, "application.ex")); !strings.Contains(got, "      [\n      GraphqlWeb.GraphQL,\n        GraphqlWeb.Telemetry,") {
		t.Fatalf("application.ex:\n%s", got)
	}
	deps := "    [\n      {:my_app_billing, in_umbrella: true},\n      " + components.ImmLibDep("imm_ql") + ",\n      {:jason, \"~> 1.2\"}\n    ]\n"
	if got := read(t, filepath.Join(n.GraphqlDir, "mix.exs")); !strings.Contains(got, deps) || !strings.Contains(deps, "{:imm_ql,") {
		t.Fatalf("mix.exs:\n%s", got)
	}
	if got := read(t, n.GraphqlTestFile); got != golden(t, "graphql_test.exs") {
		t.Fatalf("test file:\n%s", got)
	}
	if !reflect.DeepEqual(CoveredApis(a), []string{"web", "billing"}) {
		t.Fatalf("covered: %v", CoveredApis(a))
	}

	// add_auth on a project with the server: sync_graphql_auth
	if err := SyncGraphqlAuth(a); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(n.GraphqlAuthFile); err == nil {
		t.Fatal("no auth app: no access rules")
	}
	write(t, filepath.Join(a.AuthAppDir, "mix.exs"), "")
	if err := SyncGraphqlAuth(a); err != nil {
		t.Fatal(err)
	}
	withAuth := strings.Replace(covered, "auth: false,", "auth: GraphqlWeb.GraphQL.Auth,", 1)
	if got := read(t, n.GraphqlFile); got != withAuth {
		t.Fatalf("graphql.ex with auth:\n%s", got)
	}
	rules := strings.Replace(golden(t, "auth.ex"), "@access %{}", "@access %{MyApp.Metric => :user, MyApp.Report => [access: [:reports]]}", 1)
	if got := read(t, n.GraphqlAuthFile); got != rules {
		t.Fatalf("auth.ex:\n%s", got)
	}
	if got := read(t, n.GraphqlTestFile); got != golden(t, "graphql_test_auth.exs") {
		t.Fatalf("test file with auth:\n%s", got)
	}

	// gen of a tenant entity on a covered API: sync_graphql_entity
	write(t, filepath.Join(a.LibDir, "lib/my_app/repo.ex"), "  def put_account_id(account_id, opts \\\\ []) do\n")
	if err := SyncGraphqlEntity(a, "partner", "MyApp.Report"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(t, n.GraphqlRouter), "CurrentAccount") {
		t.Fatal("an API the server does not cover changed it")
	}
	if err := SyncGraphqlEntity(a, "web", "MyApp.Report"); err != nil {
		t.Fatal(err)
	}
	router := read(t, n.GraphqlRouter)
	for _, want := range []string{
		"    plug(AuthWeb.Plugs.ApiAuth)\n    plug(AuthWeb.Plugs.CurrentAccount, repo: MyApp.Repo)\n",
		"  use GraphqlWeb, :router\n\n  use Plug.ErrorHandler\n",
		"%{reason: %MyApp.TenantRequiredError{message: message}}",
	} {
		if !strings.Contains(router, want) {
			t.Fatalf("router lacks %q:\n%s", want, router)
		}
	}

	// a rerun changes nothing
	if err := CoverApis(a, []string{"web", "billing"}); err != nil {
		t.Fatal(err)
	}
	if err := InjectGraphqlServer(a); err != nil {
		t.Fatal(err)
	}
	if read(t, n.GraphqlFile) != withAuth || read(t, n.GraphqlAuthFile) != rules || read(t, n.GraphqlRouter) != router {
		t.Fatal("rerun changed files")
	}
	if got := read(t, filepath.Join(n.GraphqlDir, "mix.exs")); !strings.Contains(got, deps) {
		t.Fatalf("mix.exs after rerun:\n%s", got)
	}
}
