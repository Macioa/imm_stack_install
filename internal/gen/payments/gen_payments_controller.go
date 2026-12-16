package payments

// Ports generators/add_payments/gen_payments_controller.ts.

func GenPaymentsController(d PaymentsAppData) ([]string, error) {
	return generateAll("gen_payments_controller", []genFile{
		{d.ControllersDir, "payments_json_controller.ex", render("controller", vars(d))},
		{d.ControllersDir, "api_schemas.ex", render("api_schemas", vars(d))},
	})
}
