package payments

// Ports generators/add_payments/gen_payments_bills.ts.

func GenPaymentsBills(d PaymentsAppData) ([]string, error) {
	return generateAll("gen_payments_bills", []genFile{
		{d.PaymentsDir, "bills.ex", render("bills", vars(d))},
		{d.PaymentsDir, "provider_ids.ex", render("provider_ids", vars(d))},
	})
}
