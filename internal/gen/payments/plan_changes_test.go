package payments

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeAt(t *testing.T, content string, parts ...string) string {
	t.Helper()
	file := filepath.Join(parts...)
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

func contents(t *testing.T, file string) string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// A router and application made before plan changes get only what they lack; a rerun adds nothing.
func TestRerunAddsPlanChanges(t *testing.T) {
	d := data(t)
	router := writeAt(t, "\n    get(\"/entitlements\", PaymentsJSONController, :entitlements)\n    get(\"/\", PaymentsJSONController, :index)\n    get(\"/:id\", PaymentsJSONController, :show)\n", d.BillingDir, "lib", d.BillingApp, "router.ex")
	app := writeAt(t, "        MishkaPay.Registry,\n        BillingWeb.Payments.WebhookListener,\n        BillingWeb.Endpoint\n", d.BillingDir, "lib", d.BillingApp, "application.ex")
	test := writeAt(t, "import Config\n", d.UmbrellaDir, "config", "test", "config.exs")
	for i := 0; i < 2; i++ {
		// Edited in memory order, with nothing queued to format
		for _, s := range []step{AddPaymentsRouter, AddPaymentsApplication, AddPaymentsTestConfig} {
			if _, err := s(d); err != nil && i == 0 {
				t.Fatal(err)
			}
		}
	}
	r := contents(t, router)
	if strings.Count(r, ":switch_plan") != 1 || strings.Index(r, ":resume)") > strings.Index(r, "\"/:id\"") {
		t.Error(r)
	}
	if a := contents(t, app); strings.Count(a, "WebhookListener,\n        BillingWeb.Payments.MemberBilling,\n        BillingWeb.Endpoint") != 1 {
		t.Error(a)
	}
	if c := contents(t, test); strings.Count(c, "config :shop_app_billing, :member_billing, false\nconfig :shop_app_auth, :member_limit, nil\n") != 1 {
		t.Error(c)
	}
}

func TestBillingPanelLeavesAChangedWindow(t *testing.T) {
	d := data(t)
	file := writeAt(t, "changed window\n", d.AuthAccountUiDir, "AccountModal.tsx")
	if got, err := AddPaymentsBillingPanel(d); err != nil || len(got) != 0 || contents(t, file) != "changed window\n" {
		t.Fatal(got, err)
	}
}

// An auth app without the admin log gets no tests that need it.
func TestOlderAuthApp(t *testing.T) {
	d := data(t)
	if _, err := whenAuthLogsChanges(GenPaymentsTests)(d); err != nil || exists(d.TestDir) {
		t.Fatal("tests written", err)
	}
	if !strings.Contains(render("plan_notices", vars(d)), "AuthWeb") || strings.Contains(render("plan_notices_without_a_log", vars(d)), "AuthWeb.Accounts") {
		t.Fatal("plan notices")
	}
}
