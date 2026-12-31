package payments

// Ports generators/add_payments/gen_payments_open_checkout.ts.

func GenPaymentsOpenCheckout(d PaymentsAppData) ([]string, error) {
	return generateAll("gen_payments_open_checkout", []genFile{
		{d.PaymentsDir, "open_checkout.ex", render("open_checkout", vars(d))},
	})
}
