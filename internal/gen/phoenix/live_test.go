package phoenix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/names"
)

func liveGenerator(t *testing.T, live bool) genfile.Generator {
	dir := t.TempDir()
	g := genfile.Generator{Name: names.FromSingularSnake("order_item")}
	g.App.AppNameCamel = "MyApp"
	g.App.AppNameSnake = "my_app"
	g.App.LibDir = filepath.Join(dir, "my_app")
	g.App.UmbrellaDir = dir
	g.App.AuthAppDir = filepath.Join(dir, "auth")
	g.Target.Api = "web"
	g.Target.WebModule = "MyAppWeb"
	g.Target.WebLib = "my_app_web"
	g.Target.WebDir = filepath.Join(dir, "my_app_web")
	g.Target.Db.Main = true
	g.Target.Db.Repo = "MyApp.Repo"
	g.Target.MigrationDir = filepath.Join(dir, "migrations")
	g.Generate.Context = &genfile.Context{Name: "OrderItemContext", ApiFunctions: []string{
		"create_order_item(attrs) when is_list(attrs)",
		"delete_order_item(order_items) when is_list(order_items)",
		"update_order_item(attrs) when is_map(attrs)",
	}}
	if live {
		g.Generate.Live = &genfile.Live{Created: "insert_at_start", Updated: "insert", Deleted: "delete"}
	}
	return g
}

func TestContextLive(t *testing.T) {
	for _, live := range []bool{false, true} {
		g := liveGenerator(t, live)
		dict := contextDict(g)
		out := genApis(g.Generate.Context.ApiFunctions, dict) + livePubsub(dict)
		has := strings.Contains(out, "Broadcast.records(@topic, :created)")
		if has != live || strings.Contains(out, "def subscribe_order_items") != live {
			t.Fatalf("live=%v broadcast=%v:\n%s", live, has, out)
		}
		if !live && !strings.Contains(out, "_ = deleted") {
			t.Fatalf("non-live delete keeps deleted unused:\n%s", out)
		}
	}
}

func TestGenPhxLiveAndRouter(t *testing.T) {
	g := liveGenerator(t, true)
	if _, err := GenPhxLive(g); err != nil {
		t.Fatal(err)
	}
	stream, _ := os.ReadFile(filepath.Join(g.Target.WebDir, "lib/my_app_web/live/order_item_live/stream.ex"))
	if !strings.Contains(string(stream), "&stream_insert(&2, :order_items, &1, at: 0)") ||
		!strings.Contains(string(stream), "stream_delete(&2, :order_items, &1)") {
		t.Fatalf("stream:\n%s", stream)
	}
	router := filepath.Join(g.Target.WebDir, "lib/my_app_web/router.ex")
	_ = os.WriteFile(router, []byte("defmodule MyAppWeb.Router do\n  scope \"/api\", MyAppWeb do\n    pipe_through(:api)\n  end\nend\n"), 0o644)
	for range 2 {
		if _, err := InjectLiveRouter(g); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := os.ReadFile(router)
	s := string(raw)
	if strings.Count(s, `get("/order_item", OrderItemLive.SSE, [])`) != 1 || !strings.Contains(s, "pipeline :sse do") {
		t.Fatalf("router:\n%s", s)
	}
}

func TestSchemaContent(t *testing.T) {
	fields := []schemaField{{"tags", ectoType("array<integer>")}, {"meta", ectoType("json")}, {"done", "boolean"}}
	o := schemaOptions{timestampType: "utc_datetime"}
	s := schemaContent("MyApp.OrderItem", "order_items", fields, o)
	for _, want := range []string{"field :tags, {:array, :integer}", "field :meta, :map", "field :done, :boolean, default: false",
		"timestamps(type: :utc_datetime)", "def changeset(order_item, attrs)", "validate_required([:tags, :done])"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q:\n%s", want, s)
		}
	}
	m := migrationContent("MyApp.Repo", "order_items", fields, schemaOptions{binaryId: true, timestampType: "naive_datetime"})
	for _, want := range []string{"defmodule MyApp.Repo.Migrations.CreateOrderItems do", "create table(:order_items, primary_key: false) do",
		"add :tags, {:array, :integer}", "add :done, :boolean, default: false, null: false", "      timestamps()"} {
		if !strings.Contains(m, want) {
			t.Fatalf("missing %q:\n%s", want, m)
		}
	}
}
