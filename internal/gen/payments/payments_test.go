package payments

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

func data(t *testing.T) PaymentsAppData {
	root := t.TempDir()
	app := appdata.FromCamel("ShopApp", root, "sqlite")
	return Data(api.ApiAppData{AppData: app, ApiPort: 4005})
}

func TestTemplatesRender(t *testing.T) {
	d := data(t)
	entries, _ := templates.ReadDir("templates")
	full := tmpl.Merge(vars(d), tmpl.Vars{"setup": "", "header": "", "PLAN_COLUMNS": "", "table": "", "fields": "",
		"cast": "", "validate": "", "name": "", "doc": "", "SUBSCRIPTION_STATUSES": "", "PURCHASE_STATUSES": "", "PAYMENT_STATUSES": ""})
	for _, e := range entries {
		if _, err := tmpl.Render(mustRead(t, e.Name()), full); err != nil {
			t.Errorf("%s: %v", e.Name(), err)
		}
	}
}

func mustRead(t *testing.T, name string) string {
	raw, err := templates.ReadFile("templates/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestData(t *testing.T) {
	d := data(t)
	if d.BillingApp != "shop_app_billing" || d.Repo != "ShopApp.BillingRepo" || d.AuthRepo != "ShopApp.AuthRepo" || d.Web != "BillingWeb" {
		t.Fatalf("names: %+v", d)
	}
	if !strings.HasSuffix(filepath.ToSlash(d.SeedsFile), "apps/shop_app_billing_db/priv/billing_repo/seeds.exs") {
		t.Fatal(d.SeedsFile)
	}
}

func TestSchemas(t *testing.T) {
	d := data(t)
	files := schemas(d)
	if len(files) != 6 {
		t.Fatal(len(files))
	}
	sub := files[1].content
	for _, want := range []string{"defmodule BillingWeb.Payments.SubscriptionPlan do", `schema "subscription_plans"`, "field :trial_days, :integer, default: 0\n", ", :interval, :interval_count, :trial_days"} {
		if !strings.Contains(sub, want) {
			t.Errorf("subscription_plan missing %q", want)
		}
	}
	if !strings.Contains(files[0].content, "account_id is the auth account's id;\n  the account tree") {
		t.Error("billing_account doc")
	}
	if strings.Contains(sub, "${") && !strings.Contains(sub, "#{") {
		t.Error("unrendered placeholder")
	}
}

func TestTypescriptPort(t *testing.T) {
	d := data(t)
	out := render("requests", vars(d))
	if !strings.Contains(out, `"http://localhost:4005"`) || !strings.Contains(out, "`api/payments/${id}`") {
		t.Fatal(out[:400])
	}
	d.ApiPort = 0
	if !strings.Contains(render("requests", vars(d)), "localhost:4004") {
		t.Fatal("default port")
	}
}

func TestMigrationFilenameKeepsFirstVersion(t *testing.T) {
	dir := t.TempDir()
	if n := migrationFilename(dir); len(n) != 14+1+len(baseName) {
		t.Fatal(n)
	}
	_ = os.WriteFile(filepath.Join(dir, "20200101000000_"+baseName), nil, 0o644)
	if n := migrationFilename(dir); n != "20200101000000_"+baseName {
		t.Fatal(n)
	}
}

func TestKeysFile(t *testing.T) {
	out := keysFile("shop_app", "dev", "payments", "Payments", paymentGroups)
	for _, want := range []string{"# Payments keys for the dev environment.", "config :shop_app, :keys,\n  payments: [\n    # Stripe:", "      secret_key: \"\",\n", "      live: \"\"\n    ]\n  ]\n", "    ],\n\n    # PayPal"} {
		if !strings.Contains(out, want) {
			t.Errorf("keys file missing %q:\n%s", want, out)
		}
	}
}

func TestEditOnce(t *testing.T) {
	file := filepath.Join(t.TempDir(), "router.ex")
	_ = os.WriteFile(file, []byte("scope do\nend\n\n  if Application.compile_env(:x_billing, :dev_routes) do\n  end\n"), 0o644)
	d := data(t)
	d.BillingDir = filepath.Dir(file)
	got, err := editOnce(file, "PaymentsJSONController", `(\n\s*if Application\.compile_env\(:\w+, :dev_routes\) do)`,
		func(m string) string { return routes(d.Web) + m }, "test")
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	raw, _ := os.ReadFile(file)
	if !strings.Contains(string(raw), "plug(AuthWeb.Plugs.ApiAuth)") || !strings.Contains(string(raw), "  end\n\n\n  if Application") {
		t.Fatal(string(raw))
	}
	if again, _ := editOnce(file, "PaymentsJSONController", `x`, nil, "test"); len(again) != 0 {
		t.Fatal("second run edited")
	}
	if _, err := editOnce(file, "nope", `missing_anchor`, nil, "test"); err == nil {
		t.Fatal("missing anchor must fail")
	}
}

func TestGitignore(t *testing.T) {
	d := data(t)
	_ = os.MkdirAll(d.UmbrellaDir, 0o755)
	file := filepath.Join(d.UmbrellaDir, ".gitignore")
	_ = os.WriteFile(file, []byte("/_build\n\n\n"), 0o644)
	if _, err := AddPaymentsGitignore(d); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	if string(raw) != "/_build\n\n# mishka_installer's plugin registry (immutable -add_payments)\n/.mnesia/\n" {
		t.Fatalf("%q", raw)
	}
}

func TestWithQuietOptionalDeps(t *testing.T) {
	mix := "  def project do\n  end\n\n  defp aliases do\n    [\n      setup: []\n    ]\n  end\n"
	got := withQuietOptionalDeps(mix)
	if !strings.Contains(got, "  end\n\n  @optional_deps_not_installed [\n") || !strings.Contains(got, "@optional_deps_not_installed)\n\n  defp aliases do\n    [\n      \"deps.compile\": [&no_warn_optional_deps/1, \"deps.compile\"],\n      setup: []") {
		t.Fatal(got)
	}
	if withQuietOptionalDeps(got) != got {
		t.Fatal("not idempotent")
	}
}
