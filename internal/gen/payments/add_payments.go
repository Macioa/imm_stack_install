package payments

// Ports composite/add_payments/index.ts.

import (
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/adddb"
	"os"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
	"github.com/Macioa/imm_stack_install/internal/gen/auth"
	"github.com/Macioa/imm_stack_install/internal/gen/release"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/run"
)

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// hasAuthApp ports has_auth_app (composite/add_auth).
func hasAuthApp(app appdata.AppData) bool { return appdata.HasAuthApp(app) }

// Payments need accounts and signed-in users: run add_auth first when the project has none
func ensureAuth(app appdata.AppData) error {
	if hasAuthApp(app) {
		return nil
	}
	logx.Log(1, "YELLOW", "\nNo auth app yet: running add_auth first...\n")
	return auth.AddAuth(ApiData(app, AuthAPI), nil)
}

// addBillingDb is add_db(appData, "billing", { usedBy, movePackages: false })
func addBillingDb(app appdata.AppData, billingDir string) ([]string, error) {
	return nil, adddb.AddDb(app, "billing", adddb.Options{UsedBy: []string{billingDir}, SkipMovePackages: true})
}

// The billing API (<app>_billing) and its database (<app>_billing_db, BillingRepo), each added
// only when missing, so a billing API made earlier by -add_api still gets its database.
// add_api runs with movePackages false: the caller moves packages at its end.
func ensureBilling(app appdata.AppData) error {
	billing := ApiData(app, BillingAPI)
	d := Data(billing)
	if !exists(d.BillingDir) {
		logx.Log(2, "BLUE", "\nAdding the billing API...")
		if err := api.AddApi(billing, api.Opts{KeepPackages: true}); err != nil {
			return err
		}
	}
	if !exists(d.DbDir) {
		logx.Log(2, "BLUE", "\nAdding the billing database...")
		if _, err := addBillingDb(app, d.BillingDir); err != nil {
			return err
		}
	}
	return nil
}

type step func(PaymentsAppData) ([]string, error)

func runSteps(d PaymentsAppData, steps ...step) error {
	for _, s := range steps {
		if _, err := s(d); err != nil {
			return err
		}
	}
	return nil
}

// AddPayments: a billing API and database with plans, subscriptions, purchases and payments per auth
// account, taken through mishka_pay (Stripe, PayPal). Accounts switch and cancel plans in the account
// window's Billing panel, plans limit members, and per_member plans follow them. Running it again
// adds only what is missing.
func AddPayments(app appdata.AppData) error {
	if err := ensureAuth(app); err != nil {
		return err
	}
	if err := ensureBilling(app); err != nil {
		return err
	}
	d := Data(ApiData(app, BillingAPI))
	logx.Log(2, "BLUE", "\nAdding payments to the billing app...")
	// Files earlier steps left unformatted, in one mix format VM, not one per edit
	if err := fsgen.Flush(); err != nil {
		return err
	}
	// deps before generators, so mix format knows mishka_pay's code
	if _, err := AddPaymentsMixDependency(d); err != nil {
		return err
	}
	if err := runSteps(d, GenPaymentsSchemas, GenPaymentsGateway, GenPaymentsContext, GenPaymentsSubscriptions,
		GenPaymentsLimits, GenPaymentsPlanNotices, GenPaymentsOpenCheckout, GenPaymentsBillingUi, GenPaymentsBills,
		GenPaymentsController, GenPaymentsMigration, GenPaymentsSeeds, whenAuthLogsChanges(GenPaymentsTests),
		whenAuthLogsChanges(GenPaymentsSubscriptionTests), GenPaymentsTypescript); err != nil {
		return err
	}
	logx.Log(2, "BLUE", "\nWiring payments into config, the endpoint and the router...")
	// Files earlier steps left unformatted, in one mix format VM, not one per edit
	if err := fsgen.Flush(); err != nil {
		return err
	}
	// shared config files, injected one after another
	if err := runSteps(d, AddPaymentsConfig, AddPaymentsRuntimeConfig, AddPaymentsTestConfig, AddPaymentsKeys, AddPaymentsApplication,
		AddPaymentsEndpoint, AddPaymentsRouter, AddPaymentsSeeds, AddPaymentsBillingPanel, AddPaymentsGitignore); err != nil {
		return err
	}
	// Formatted before the dep manager recompiles: until the next compile, mix format then fails with
	// "Unknown dependency" for every import_deps entry, and the queued files are left as written
	if err := fsgen.Flush(); err != nil {
		return err
	}
	if _, err := release.InjectPackagesToDepManager(d.AppData); err != nil {
		return err
	}
	// dep manager recompiled so mishka_pay's apps start before billing
	if _, err := run.Shell(d.UmbrellaDir, "mix deps.compile imm_dep_manager --force", run.Opts{Caller: "add_payments"}); err != nil {
		return err
	}
	logx.Log(2, "GREEN", "\nPayments added.")
	return nil
}
