package payments

// Ports generators/add_payments/gen_payments_migration.ts.

import (
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
	"os"
	"strings"
	"time"
)

const baseName = "create_billing_tables.exs"

// version: new Date().toISOString() digits to the second (UTC)
func version() string { return time.Now().UTC().Format("20060102150405") }

// A rerun keeps the migration's first version, so Ecto never sees it twice
func migrationFilename(dir string) string {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), baseName) {
			return e.Name()
		}
	}
	return version() + "_" + baseName
}

func migration(d PaymentsAppData) string {
	return render("migration", tmpl.Merge(vars(d), tmpl.Vars{"PLAN_COLUMNS": render("plan_columns", nil)}))
}

func GenPaymentsMigration(d PaymentsAppData) ([]string, error) {
	return one(fsgen.Generate(d.MigrationsDir, migrationFilename(d.MigrationsDir), migration(d), "gen_payments_migration"))
}

func GenPaymentsSeeds(d PaymentsAppData) ([]string, error) {
	return one(fsgen.Generate(d.PaymentsDir, "seeds.ex", render("seeds", vars(d)), "gen_payments_seeds"))
}
