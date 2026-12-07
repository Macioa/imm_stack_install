package payments

// Ports generators/add_payments/gen_payments_typescript.ts.

import (
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"path/filepath"
)

func GenPaymentsTypescript(d PaymentsAppData) ([]string, error) {
	return one(fsgen.Generate(filepath.Join(d.TypescriptDir, "requests"), "Payments.tsx", render("requests", vars(d)), "gen_payments_typescript"))
}
