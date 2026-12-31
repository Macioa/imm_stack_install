package payments

// Ports generators/add_payments/gen_payments_subscriptions.ts.

func GenPaymentsSubscriptions(d PaymentsAppData) ([]string, error) {
	return generateAll("gen_payments_subscriptions", []genFile{
		{d.PaymentsDir, "access.ex", render("access", vars(d))},
		{d.PaymentsDir, "members.ex", render("members", vars(d))},
		{d.PaymentsDir, "subscriptions.ex", render("subscriptions", vars(d))},
		{d.PaymentsDir, "member_billing.ex", render("member_billing", vars(d))},
	})
}
