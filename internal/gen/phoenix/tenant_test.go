package phoenix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
)

func TestTenantSchemaAndMigration(t *testing.T) {
	fields := []schemaField{{"title", "string"}}
	o := schemaOptions{binaryId: true, timestampType: "naive_datetime", tenantRepo: "MyApp.Repo"}
	schema := schemaContent("MyApp.Note", "notes", fields, o)
	for _, want := range []string{
		"    field :title, :string\n    field :account_id, :binary_id\n",
		"    |> validate_required([:title])\n    |> put_change(:account_id, note.account_id || MyApp.Repo.get_account_id())\n",
		"  end\n\n  @doc false\n  def __tenant__, do: true\nend\n",
	} {
		if !strings.Contains(schema, want) {
			t.Fatalf("schema lacks %q:\n%s", want, schema)
		}
	}
	migration := migrationContent("MyApp.Repo", "notes", fields, o)
	if !strings.Contains(migration, "      add :title, :string\n      add :account_id, :binary_id, null: false\n") ||
		!strings.Contains(migration, "    end\n\n    create index(:notes, [:account_id])\n  end\nend\n") {
		t.Fatalf("migration:\n%s", migration)
	}
	o.tenantRepo = ""
	if s := schemaContent("MyApp.Note", "notes", fields, o); strings.Contains(s, "account_id") {
		t.Fatalf("a plain entity has no account:\n%s", s)
	}
}

func TestEditOnce(t *testing.T) {
	file := filepath.Join(t.TempDir(), "router.ex")
	_ = os.WriteFile(file, []byte("  use MyAppWeb, :router\n  scope\n"), 0o644)
	add := func(m string) string { return m + "  # added\n" }
	if _, err := editOnce(file, "# added", tenantRouterUse, add); err != nil {
		t.Fatal(err)
	}
	if _, err := editOnce(file, "# added", tenantRouterUse, add); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	if string(raw) != "  use MyAppWeb, :router\n  # added\n  scope\n" {
		t.Fatalf("edited once: %q", raw)
	}
	if _, err := editOnce(file, "absent", fsgen.MustRe(`nothing here`, ""), add); err == nil {
		t.Fatal("a missing anchor must be an error")
	}
}

func TestTenantApiAuthSkipsSsePipeline(t *testing.T) {
	router := "  pipeline :sse do\n    plug(AuthWeb.Plugs.ApiAuth)\n  end\n\n  pipeline :api do\n    plug(:accepts, [\"json\"])\n    plug(AuthWeb.Plugs.ApiAuth)\n  end\n"
	m, _ := tenantApiAuth.FindStringMatch(router)
	if m == nil || !strings.HasPrefix(m.String(), "pipeline :api do") {
		t.Fatalf("matched %v", m)
	}
}

func TestAccessTestsOnlyWithAuthTags(t *testing.T) {
	g := liveGenerator(t, true)
	g.Generate.Live = &genfile.Live{}
	if out, err := GenPhxLiveAccessTests(g); out != "" || err != nil {
		t.Fatalf("no auth_tags writes nothing: %q %v", out, err)
	}
	g.Generate.Live.AuthTags = []string{"orders"}
	g.Generate.HttpController = &genfile.Controller{Name: "OrderItemController"}
	if _, err := GenPhxLiveAccessTests(g); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(g.Target.WebDir, "test/my_app_web/access/order_item_access_db_test.exs"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`for path <- ["/sse/order_item", "/api/order_item"] do`, `test "/api/order_item answers 200 with the grant"`, `AuthRepo.insert!(%AccessTag{name: "orders"}, on_conflict: :nothing)`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("db test lacks %q", want)
		}
	}
}
