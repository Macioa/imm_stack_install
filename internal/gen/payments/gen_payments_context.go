package payments

// Ports generators/add_payments/gen_payments_context.ts.

import (
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"path/filepath"
)

func generateAll(caller string, files []genFile) ([]string, error) {
	out := []string{}
	for _, g := range files {
		f, err := fsgen.Generate(g.dir, g.name, g.content, caller)
		if err != nil {
			return out, err
		}
		out = append(out, f)
	}
	return out, nil
}

func GenPaymentsContext(d PaymentsAppData) ([]string, error) {
	return one(fsgen.Generate(filepath.Join(d.PaymentsDir, ".."), "payments.ex", render("context", vars(d)), "gen_payments_context"))
}
