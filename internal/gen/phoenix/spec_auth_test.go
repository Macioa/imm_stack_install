package phoenix

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/genfile"
)

func TestAuthDeclaration(t *testing.T) {
	cases := []struct {
		hasAuth bool
		tags    []string
		tenant  bool
		want    string
	}{
		{false, []string{"admin"}, true, ":public"},
		{true, nil, false, ":user"},
		{true, []string{"admin", "billing:read"}, false, `access: [:admin, :"billing:read"]`},
		{true, nil, true, "owner: [account: :current]"},
		{true, []string{"admin"}, true, "access: [:admin], owner: [account: :current]"},
	}
	for _, c := range cases {
		if got := authDeclaration(c.hasAuth, c.tags, c.tenant); got != c.want {
			t.Errorf("authDeclaration(%v, %v, %v) = %q, want %q", c.hasAuth, c.tags, c.tenant, got, c.want)
		}
	}
}

func TestDeclares(t *testing.T) {
	headers := []string{
		"create(conn, order_item_list) when is_list(order_item_list)",
		"create(conn, order_item_params) when is_map(order_item_params)",
		"routed_index(conn, entity_queries, page_queries) when entity_queries == %{}",
		`show(conn, %{"id" => id})`,
	}
	want := []bool{true, false, false, true}
	for i := range headers {
		if got := declares(headers, i); got != want[i] {
			t.Errorf("declares(%d) = %v", i, got)
		}
	}
	if got := actionDeclaration("show", ":user"); got != "@spec show(Plug.Conn.t(), map() | list()) :: action_result()\n@auth :user\n" {
		t.Errorf("actionDeclaration: %q", got)
	}
}

var markLine = regexp.MustCompile(`(?m)^# \*\* IMMUTABLE .*\n`)

func controllerGenerator(t *testing.T) genfile.Generator {
	g := liveGenerator(t, false)
	g.Generate.Schema = "OrderItem"
	g.Generate.HttpController = &genfile.Controller{Name: "OrderItemController", Routes: []string{
		"routed_index(conn, entity_queries, page_queries) when entity_queries == %{}",
		"create(conn, order_item_list) when is_list(order_item_list)",
		"create(conn, order_item_params) when is_map(order_item_params)",
		"custom(conn, params)",
	}}
	return g
}

func TestGenPhxControllerDeclaresSpecAndAuth(t *testing.T) {
	g := controllerGenerator(t)
	file, err := GenPhxController(g)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	out := markLine.ReplaceAllString(string(raw), "")
	for _, want := range []string{
		"use MyAppWeb, :controller\nuse ImmSpecNSwag.DeclareAuth\nplug MyApp.Plugs.ListAsJSON\n",
		"alias MyApp.OrderItem\nalias MyApp.OrderItemContext\n\naction_fallback MyAppWeb.FallbackController\n\nalias MyAppWeb.FallbackController\n\n" +
			"@typedoc \"Each action renders its JSON view (see its response types) or hands an error to the fallback.\"\n" +
			"@type action_result :: Plug.Conn.t() | FallbackController.result()\n\n" +
			"@spec index(Plug.Conn.t(), map() | list()) :: action_result()\n@auth :public\ndef index(conn, params) do\n",
		"\n    defp routed_index(conn, entity_queries, page_queries) when entity_queries == %{} do\n",
		"@spec create(Plug.Conn.t(), map() | list()) :: action_result()\n@auth :public\n    def create(conn, order_item_list) when is_list(order_item_list) do\n" +
			"      case OrderItemContext.create_order_item(order_item_list) do\n        {:ok, order_items, []} ->\n          conn\n",
		"@spec custom(Plug.Conn.t(), map() | list()) :: action_result()\n@auth :public\n    def custom(conn, params) do\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("controller lacks %q:\n%s", want, out)
		}
	}
	if strings.Count(out, "@spec create(") != 1 || strings.Contains(out, "@spec routed_index") {
		t.Fatalf("only an action's first clause declares it:\n%s", out)
	}

	// With the auth app, tags and a tenant entity
	_ = os.MkdirAll(g.App.AuthAppDir, 0o755)
	g.Tenant = true
	g.Generate.HttpController.AuthTags = []string{"orders"}
	if _, err := GenPhxController(g); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(file)
	if !strings.Contains(string(raw), "@auth access: [:orders], owner: [account: :current]\ndef index(conn, params) do") {
		t.Fatalf("controller:\n%s", raw)
	}
}

func TestGenJsonHandlerTypes(t *testing.T) {
	g := controllerGenerator(t)
	g.Target.SchemaOptions.BinaryId = true
	types := genfile.Types{"ImmutableGlobal": &genfile.TypeDict{EX: []genfile.Field{
		{Key: "title", Value: "string"}, {Key: "tags", Value: "array<integer>"}, {Key: "meta", Value: "json"}, {Key: "body", Value: "embedded"},
	}}}
	file, err := GenJsonHandler(g, types)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	out := string(raw)
	for _, want := range []string{
		"  alias ImmSpecNSwag.ImmErrorBody, as: ErrorBody\n  alias MyApp.Utils.MapUtil\n\n  alias MyApp.OrderItem\n\n" +
			"  @type order_item_payload :: %{\n          id: Ecto.UUID.t() | nil,\n          title: String.t() | nil,\n" +
			"          tags: [integer()] | nil,\n          meta: map() | nil,\n          body: String.t() | nil\n        }\n",
		"  @spec show(map()) :: show_response()\n  def show(%{order_items: order_items, query_data: q}) when is_list(order_items) do\n",
		"      failed: Enum.map(failed_changesets, &ErrorBody.changeset/1)\n",
		"  @spec transform([OrderItem.t() | map()]) :: [order_item_payload()]\n  @spec transform(OrderItem.t() | map()) :: order_item_payload()\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("json handler lacks %q:\n%s", want, out)
		}
	}

	g.Generate.Schema = ""
	g.Target.SchemaOptions.BinaryId = false
	if _, err := GenJsonHandler(g, types); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(file)
	if out := string(raw); !strings.Contains(out, "  alias MyApp.Utils.MapUtil\n\n  @type order_item_payload :: %{\n          id: integer() | nil,\n") ||
		!strings.Contains(out, "  @spec transform([map()]) :: [order_item_payload()]\n") {
		t.Fatalf("json handler without a schema:\n%s", out)
	}
}

func TestSchemaTypespecAndEmbedded(t *testing.T) {
	fields := []schemaField{{"title", "string"}, {"body", "embedded"}, {"tags", "array<integer>"}, {"meta", ectoType("json")}}
	o := schemaOptions{binaryId: true, timestampType: "utc_datetime_usec", tenantRepo: "MyApp.Repo"}
	schema := schemaContent("MyApp.Note", "notes", fields, o)
	want := "defmodule MyApp.Note do\n  use ImmEmbed.Schema\n  import Ecto.Changeset\n\n" +
		"  @primary_key {:id, :binary_id, autogenerate: true}\n  @foreign_key_type :binary_id\n\n" +
		"  @type t :: %__MODULE__{\n          id: Ecto.UUID.t() | nil,\n          title: String.t() | nil,\n          body: String.t() | nil,\n" +
		"          tags: [integer()] | nil,\n          meta: map() | nil,\n          account_id: Ecto.UUID.t() | nil,\n" +
		"          inserted_at: DateTime.t() | nil,\n          updated_at: DateTime.t() | nil\n        }\n\n" +
		"  schema \"notes\" do\n    field :title, :string\n    field :body, :embedded\n    field :tags, {:array, :integer}\n    field :meta, :map\n" +
		"    field :account_id, :binary_id\n\n    timestamps(type: :utc_datetime_usec)\n  end\n"
	if !strings.HasPrefix(schema, want) {
		t.Fatalf("schema:\n%s", schema)
	}
	if !strings.Contains(schema, "    |> validate_required([:title, :body, :tags])") {
		t.Fatalf("required fields:\n%s", schema)
	}

	plain := schemaContent("MyApp.Note", "notes", fields[:1], schemaOptions{timestampType: "naive_datetime"})
	if !strings.HasPrefix(plain, "defmodule MyApp.Note do\n  use Ecto.Schema\n  import Ecto.Changeset\n\n\n  @type t :: %__MODULE__{\n          id: integer() | nil,\n"+
		"          title: String.t() | nil,\n          inserted_at: NaiveDateTime.t() | nil,\n          updated_at: NaiveDateTime.t() | nil\n        }\n\n  schema \"notes\" do\n") {
		t.Fatalf("plain schema:\n%s", plain)
	}

	migration := migrationContent("MyApp.Repo", "notes", fields[:2], schemaOptions{timestampType: "naive_datetime"})
	wantMigration := "defmodule MyApp.Repo.Migrations.CreateNotes do\n  use Ecto.Migration\n\n  import ImmEmbed.Migration\n\n  def change do\n" +
		"    create table(:notes) do\n      add :title, :string\n      add_embedded :body\n\n      timestamps()\n    end\n\n" +
		"    embedded_indexes(:notes, :body)\n  end\nend\n"
	if migration != wantMigration {
		t.Fatalf("migration:\n%s", migration)
	}
	if m := migrationContent("MyApp.Repo", "notes", fields[:1], schemaOptions{timestampType: "naive_datetime"}); m !=
		"defmodule MyApp.Repo.Migrations.CreateNotes do\n  use Ecto.Migration\n\n  def change do\n    create table(:notes) do\n      add :title, :string\n\n      timestamps()\n    end\n  end\nend\n" {
		t.Fatalf("plain migration:\n%s", m)
	}
}

func TestInvalidAttrs(t *testing.T) {
	fields := []genfile.Field{{Key: "title", Value: "string"}, {Key: "count", Value: "integer"}, {Key: "done", Value: "boolean"}, {Key: "meta", Value: "json"}}
	// The last field a row needs is dropped: a boolean has a default and a map is optional
	if got := invalidAttrs(fields); got != `%{title: "1", done: true, meta: %{"key" => "1"}}` {
		t.Fatalf("invalid attrs: %s", got)
	}
	if got := moduleAttrs(fields[:1]); got != "\n  @valid_attrs %{title: \"1\"}\n  @update_attrs %{title: \"2\"}\n  @invalid_attrs %{}" {
		t.Fatalf("module attrs: %q", got)
	}
	optional := fields[2:]
	if got := invalidAttrs(optional); got != "" {
		t.Fatalf("an entity valid without any field has no invalid attrs: %s", got)
	}
	if got := moduleAttrs(optional); strings.Contains(got, "@invalid_attrs") {
		t.Fatalf("module attrs: %q", got)
	}
}

func TestContextTestPartialSuccessNeedsInvalidAttrs(t *testing.T) {
	for _, c := range []struct {
		typ  string
		want bool
	}{{"string", true}, {"boolean", false}} {
		g := liveGenerator(t, false)
		g.Generate.Test = true
		types := genfile.Types{"Schema": &genfile.TypeDict{EX: []genfile.Field{{Key: "flag", Value: c.typ}}}}
		file, err := GenPhxContextTest(g, types)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(file)
		out := string(raw)
		if !strings.Contains(out, `test "create_order_item/1 creates multiple order_items" do`) ||
			strings.Contains(out, "creates some order_items with partial success") != c.want ||
			strings.Contains(out, "@invalid_attrs") != c.want {
			t.Fatalf("%s:\n%s", c.typ, out)
		}
		if filepath.Base(file) != "order_item_context_test.exs" {
			t.Fatalf("file %s", file)
		}
	}
}
