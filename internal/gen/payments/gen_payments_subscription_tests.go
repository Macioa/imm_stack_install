package payments

// Ports generators/add_payments/gen_payments_subscription_tests.ts.

func GenPaymentsSubscriptionTests(d PaymentsAppData) ([]string, error) {
	return generateAll("gen_payments_subscription_tests", []genFile{
		{d.TestDir, "subscriptions_test.exs", render("subscriptions_test", vars(d))},
	})
}
