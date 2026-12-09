package payments

// Ports generators/add_payments/gen_payments_controller.ts.

import (
	"github.com/Macioa/imm_stack_install/internal/tmpl"
	"path/filepath"
)

// ApiAuth ports api_auth: the bearer token plug, also used by gen for add_api apps with access tags.
func ApiAuth(web, authWeb string) string {
	return render("api_auth", tmpl.Vars{"Web": web, "AuthWeb": authWeb})
}

func GenPaymentsController(d PaymentsAppData) ([]string, error) {
	return generateAll("gen_payments_controller", []genFile{
		{d.ControllersDir, "payments_json_controller.ex", render("controller", vars(d))},
		{d.ControllersDir, "api_schemas.ex", render("api_schemas", vars(d))},
		{filepath.Join(d.ControllersDir, "../plugs"), "api_auth.ex", ApiAuth(d.Web, d.AuthWeb)},
	})
}
