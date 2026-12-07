package payments

// Ports generators/add_payments/gen_payments_schemas.ts.

import (
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Statuses follow mishka_pay's MishkaPay.Subscription and MishkaPay.Payment
const (
	subscriptionStatuses = "~w(incomplete incomplete_expired trialing active past_due unpaid paused canceled)"
	purchaseStatuses     = "~w(pending paid refunded canceled)"
	paymentStatuses      = "~w(pending requires_action authorized paid partially_refunded refunded failed canceled)"
)

func header(web, name, doc string) string {
	return render("schema_0", tmpl.Vars{"Web": web, "name": name, "doc": doc})
}

func withHeader(t, web, name, doc string, extra tmpl.Vars) string {
	return render(t, tmpl.Merge(tmpl.Vars{"Web": web, "header": header(web, name, doc)}, extra))
}

func plan(web, name, table, doc, fields, cast, validate string) string {
	return withHeader("schema_2", web, name, doc, tmpl.Vars{"table": table, "fields": fields, "cast": cast, "validate": validate})
}

func schemas(d PaymentsAppData) []genFile {
	dir, w := d.PaymentsDir, d.Web
	return []genFile{
		{dir, "billing_account.ex", withHeader("schema_1", w, "BillingAccount",
			"Billing for one auth account: its provider customer ids. account_id is the auth account's id;\n  the account tree is read from auth when needed, never copied here.", nil)},
		{dir, "subscription_plan.ex", plan(w, "SubscriptionPlan", "subscription_plans",
			`A recurring plan. coverage "self" covers the subscribing account, "subtree" its subaccounts too.`,
			render("schema_3", nil), ", :interval, :interval_count, :trial_days", render("schema_4", nil))},
		{dir, "purchase_plan.ex", plan(w, "PurchasePlan", "purchase_plans",
			`A one-time purchase. coverage "self" covers the buying account, "subtree" its subaccounts too.`, "", "", "")},
		{dir, "subscription.ex", withHeader("schema_5", w, "Subscription",
			"An account's subscription to a plan. Status and periods are what the provider last answered\n  (MishkaPay.Subscription); user_id is the auth user who subscribed.",
			tmpl.Vars{"SUBSCRIPTION_STATUSES": subscriptionStatuses})},
		{dir, "purchase.ex", withHeader("schema_6", w, "Purchase",
			"What an account bought once. Refunding its payment refunds the purchase.",
			tmpl.Vars{"PURCHASE_STATUSES": purchaseStatuses})},
		{dir, "payment.ex", withHeader("schema_7", w, "Payment",
			"One charge or refund through a provider, for a subscription or a purchase. Its id is the\n  reference the provider echoes back.",
			tmpl.Vars{"PAYMENT_STATUSES": paymentStatuses})},
	}
}

func GenPaymentsSchemas(d PaymentsAppData) ([]string, error) {
	return generateAll("gen_payments_schemas", schemas(d))
}
