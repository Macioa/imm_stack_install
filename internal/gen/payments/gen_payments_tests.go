package payments

// Ports generators/add_payments/gen_payments_tests.ts: the payments context, controller and
// gateway adapter tests.

import (
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

func testVars(d PaymentsAppData) tmpl.Vars {
	return tmpl.Merge(vars(d), tmpl.Vars{"setup": render("test_setup", vars(d))})
}

func GenPaymentsTests(d PaymentsAppData) ([]string, error) {
	return generateAll("gen_payments_tests", []genFile{
		{d.TestDir, "payments_test.exs", render("context_test", testVars(d))},
		{d.TestDir, "payments_json_controller_test.exs", render("controller_test", testVars(d))},
		// The real adapter: mishka_pay's HTTP calls are stubbed, so no keys, network or database
		{d.TestDir, "mishka_pay_test.exs", render("gateway_test", vars(d))},
	})
}
