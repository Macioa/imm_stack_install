package payments

// Ports generators/add_payments/gen_payments_migration.ts.

import (
	"os"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/textutil"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

const (
	baseName        = "create_billing_tables.exs"
	planChangesName = "add_plan_changes_to_billing.exs"
)

// A rerun keeps a migration's first version, so Ecto never sees it twice. A new one is numbered after
// those already in dir, so the second of this run comes one second later, as in TS
func migrationFilename(dir, baseName string) string {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), baseName) {
			return e.Name()
		}
	}
	return textutil.MigrationTimestamp(dir) + "_" + baseName
}

func migration(d PaymentsAppData) string {
	return render("migration", tmpl.Merge(vars(d), tmpl.Vars{"PLAN_COLUMNS": render("plan_columns", nil)}))
}

func GenPaymentsMigration(d PaymentsAppData) ([]string, error) {
	created, err := one(fsgen.Generate(d.MigrationsDir, migrationFilename(d.MigrationsDir, baseName), migration(d), "gen_payments_migration"))
	if err != nil {
		return nil, err
	}
	// A migration of its own, so a project that ran the first one gets these columns on a rerun
	changes, err := one(fsgen.Generate(d.MigrationsDir, migrationFilename(d.MigrationsDir, planChangesName), render("plan_changes_migration", vars(d)), "gen_payments_migration"))
	return append(created, changes...), err
}

func GenPaymentsSeeds(d PaymentsAppData) ([]string, error) {
	return one(fsgen.Generate(d.PaymentsDir, "seeds.ex", render("seeds", vars(d)), "gen_payments_seeds"))
}
