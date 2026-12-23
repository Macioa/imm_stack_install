package phoenix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/genfile"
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

func embeddedGenerator(t *testing.T) genfile.Generator {
	g := liveGenerator(t, false)
	g.Target.Db.Main = false
	g.Target.Db.OtpApp = "my_app_docs_db"
	g.Target.Db.Repo = "MyApp.DocsRepo"
	g.Target.Db.RepoFile = "docs_repo.ex"
	g.Target.Db.DbDir = filepath.Join(g.App.UmbrellaDir, "apps/my_app_docs_db")
	return g
}

func TestHasEmbedded(t *testing.T) {
	plain := genfile.Types{"Schema": &genfile.TypeDict{EX: []genfile.Field{{Key: "title", Value: "string"}}}}
	embedded := genfile.Types{"ImmutableGlobal": &genfile.TypeDict{EX: []genfile.Field{{Key: "body", Value: "embedded"}}}}
	if HasEmbedded(plain) || !HasEmbedded(embedded) || HasEmbedded(genfile.Types{}) {
		t.Fatal("HasEmbedded")
	}
}

func TestGenEmbeddedSetup(t *testing.T) {
	g := embeddedGenerator(t)
	if _, err := GenEmbeddedSetup(g); err != nil {
		t.Fatal(err)
	}
	types := filepath.Join(g.Target.Db.DbDir, "lib/my_app/docs_repo/postgrex_types.ex")
	if got := read(t, types); got != "require ImmEmbed.PostgrexTypes\nImmEmbed.PostgrexTypes.define(MyApp.DocsRepo.PostgrexTypes)\n" {
		t.Fatalf("postgrex types: %q", got)
	}
	migration := filepath.Join(g.Target.MigrationDir, "20000101000003_setup_embedded.exs")
	want := "defmodule MyApp.DocsRepo.Migrations.SetupEmbedded do\n  use Ecto.Migration\n  import ImmEmbed.Migration\n\n  def up, do: setup()\n  def down, do: teardown()\nend\n"
	if got := read(t, migration); got != want {
		t.Fatalf("setup migration: %q", got)
	}

	// Written once: a changed file is kept, and any *_setup_embedded.exs counts as the migration
	write(t, types, "# mine\n")
	_ = os.Rename(migration, filepath.Join(g.Target.MigrationDir, "20260101000000_setup_embedded.exs"))
	if _, err := GenEmbeddedSetup(g); err != nil {
		t.Fatal(err)
	}
	if read(t, types) != "# mine\n" || fileExists(migration) {
		t.Fatal("the embedded setup is written once")
	}
}

func TestInjectEmbedded(t *testing.T) {
	g := embeddedGenerator(t)
	config := filepath.Join(g.App.UmbrellaDir, "config")
	mix := filepath.Join(g.Target.Db.DbDir, "mix.exs")
	write(t, mix, "  defp deps do\n    [\n      {:ecto_sql, \"~> 3.10\"}\n    ]\n  end\n")
	write(t, filepath.Join(config, "config.exs"), "import Config\n\nconfig :my_app, :x, 1\n\n# Env config\n# comes last\nimport_config \"#{config_env()}/config.exs\"\n")
	write(t, filepath.Join(config, "runtime.exs"), "import Config\n\nconfig :my_app, :y, 2\n\n\n")
	write(t, filepath.Join(config, "prod/external_service_keys/embedding.exs"), "# pasted secrets\n")
	for range 2 {
		if err := InjectEmbedded(g); err != nil {
			t.Fatal(err)
		}
	}
	dep := components.ImmLibDep("imm_embed")
	if got := read(t, mix); got != "  defp deps do\n    [\n      "+dep+",\n      {:ecto_sql, \"~> 3.10\"}\n    ]\n  end\n" {
		t.Fatalf("mix.exs: %q", got)
	}
	wantConfig := "import Config\n\nconfig :my_app, :x, 1\n\nconfig :my_app_docs_db, MyApp.DocsRepo, types: MyApp.DocsRepo.PostgrexTypes\n\n" +
		"# Env config\n# comes last\nimport_config \"#{config_env()}/config.exs\"\n"
	if got := read(t, filepath.Join(config, "config.exs")); got != wantConfig {
		t.Fatalf("config.exs: %q", got)
	}
	wantRuntime := "import Config\n\nconfig :my_app, :y, 2\n\n# ** EMBEDDED **\nif token = MyApp.Settings.get(\"HUGGINGFACE_API_KEY\"),\n" +
		"  do: config(:torus, Torus.Embeddings.HuggingFace, token: token)\n"
	if got := read(t, filepath.Join(config, "runtime.exs")); got != wantRuntime {
		t.Fatalf("runtime.exs: %q", got)
	}
	wantKeys := "import Config\n\n# Embedding keys for the dev environment.\n#\n" +
		"# Read by MyApp.Settings when the app starts, and named <GROUP>_<KEY> (email: [api_key: \"\"] is\n" +
		"# EMAIL_API_KEY). A value here wins over the env var of that name, which wins over Infisical; a blank\n" +
		"# one leaves it to them. With APP_ENV=prod this file is ignored: set the value in Infisical, or push\n" +
		"# it there with MIX_ENV=prod mix infisical.add_local_keys. Never commit real secrets.\n" +
		"# A feature whose keys are missing everywhere is switched off.\n\n" +
		"config :my_app, :keys,\n  embedding: [\n" +
		"    # Hugging Face token for imm_embed's default embedder (embedded fields).\n    huggingface: [\n      api_key: \"\"\n    ]\n  ]\n"
	if got := read(t, filepath.Join(config, "dev/external_service_keys/embedding.exs")); got != wantKeys {
		t.Fatalf("dev keys:\n%s", got)
	}
	for _, env := range []string{"test", "docker"} {
		if got := read(t, filepath.Join(config, env, "external_service_keys/embedding.exs")); !strings.Contains(got, "# Embedding keys for the "+env+" environment.") {
			t.Fatalf("%s keys:\n%s", env, got)
		}
	}
	if got := read(t, filepath.Join(config, "prod/external_service_keys/embedding.exs")); got != "# pasted secrets\n" {
		t.Fatalf("a keys file is never overwritten: %q", got)
	}
}

func TestGenAccessTagsMigration(t *testing.T) {
	g := liveGenerator(t, true)
	g.App.AuthMigrationsDir = filepath.Join(g.App.UmbrellaDir, "auth_migrations")
	g.Generate.HttpController = &genfile.Controller{Name: "OrderItemController", AuthTags: []string{"orders", "billing:read"}}
	g.Generate.Live.AuthTags = []string{"orders", "live"}
	if out, err := GenAccessTagsMigration(g); out != "" || err != nil {
		t.Fatalf("no auth app writes nothing: %q %v", out, err)
	}
	_ = os.MkdirAll(g.App.AuthAppDir, 0o755)
	file, err := GenAccessTagsMigration(g)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(file, "_register_order_item_access_tags.exs") || len(filepath.Base(file)) != len("20260101000000_register_order_item_access_tags.exs") {
		t.Fatalf("file %s", file)
	}
	want := "defmodule MyApp.AuthRepo.Migrations.RegisterOrderItemAccessTags do\n  @moduledoc \"\"\"\n" +
		"  Registers the access tags the order_item genfile requires (its auth_tags), so they can be granted.\n" +
		"  Rolling back keeps them: other routes may require them and users may hold them.\n  \"\"\"\n  use Ecto.Migration\n\n" +
		"  @tags [\"orders\", \"billing:read\", \"live\"]\n\n  def up do\n    Enum.each(@tags, fn tag ->\n      execute(\"\"\"\n" +
		"      INSERT INTO access_tags (name, \"desc\", inserted_at, updated_at)\n" +
		"      VALUES ('#{tag}', 'Required by the order_item routes', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)\n" +
		"      ON CONFLICT (name) DO NOTHING\n      \"\"\")\n    end)\n  end\n\n  def down, do: :ok\nend\n"
	if got := read(t, file); got != want {
		t.Fatalf("migration:\n%s", got)
	}

	// Regenerating reuses the entity's migration
	kept := filepath.Join(g.App.AuthMigrationsDir, "20200101000000_register_order_item_access_tags.exs")
	_ = os.Rename(file, kept)
	g.Generate.Live.AuthTags = nil
	again, err := GenAccessTagsMigration(g)
	if err != nil || again != kept {
		t.Fatalf("reused %q, want %q (%v)", again, kept, err)
	}
	if !strings.Contains(read(t, kept), "  @tags [\"orders\", \"billing:read\"]\n") {
		t.Fatalf("migration:\n%s", read(t, kept))
	}

	g.Generate.HttpController.AuthTags = nil
	if out, err := GenAccessTagsMigration(g); out != "" || err != nil {
		t.Fatalf("no tags writes nothing: %q %v", out, err)
	}
}

func TestGenLiveSseWrittenOnce(t *testing.T) {
	g := liveGenerator(t, true)
	g.Target.WebModule, g.Target.WebLib = "BillingWeb", "my_app_billing"
	g.Target.WebDir = filepath.Join(g.App.UmbrellaDir, "my_app_billing")
	if _, err := GenPhxLive(g); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(g.Target.WebDir, "lib/my_app_billing/live/live_sse.ex")
	if got := read(t, file); !strings.HasPrefix(got, "defmodule BillingWeb.LiveSSE do\n  @moduledoc \"\"\"\n") ||
		!strings.Contains(got, "(`mount`, `insert` with `at`, `delete` with `id`).") {
		t.Fatalf("LiveSSE:\n%s", got)
	}
	sse := read(t, filepath.Join(g.Target.WebDir, "lib/my_app_billing/live/order_item_live/sse.ex"))
	if !strings.Contains(sse, "  alias MyApp.OrderItemContext\n\n  alias BillingWeb.LiveSSE\n\n  alias BillingWeb.OrderItemJSON\n") {
		t.Fatalf("sse:\n%s", sse)
	}
	write(t, file, "# mine\n")
	if _, err := GenPhxLive(g); err != nil {
		t.Fatal(err)
	}
	if read(t, file) != "# mine\n" {
		t.Fatal("an app's LiveSSE is kept")
	}
}
