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

// planExtra is what a plan adds to the fields every plan has.
type planExtra struct{ attributes, fields, cast, validate, helpers string }

func plan(web, name, table, doc string, x planExtra) string {
	return withHeader("schema_2", web, name, doc, tmpl.Vars{"table": table, "attributes": x.attributes, "fields": x.fields,
		"cast": x.cast, "validate": x.validate, "helpers": x.helpers})
}

func schemas(d PaymentsAppData) []genFile {
	dir, w := d.PaymentsDir, d.Web
	return []genFile{
		{dir, "billing_account.ex", withHeader("schema_1", w, "BillingAccount",
			"Billing for one auth account: its provider customer ids. account_id is the auth account's id;\n  the account tree is read from auth when needed, never copied here.", nil)},
		{dir, "subscription_plan.ex", plan(w, "SubscriptionPlan", "subscription_plans", render("schema_4", tmpl.Vars{"Web": w}), planExtra{
			attributes: render("schema_5", nil),
			fields:     render("schema_6", nil),
			cast:       ", :interval, :interval_count, :trial_days, :pricing, :audience, :tier, :limits",
			validate:   render("schema_7", nil),
			helpers:    render("schema_3", nil),
		})},
		{dir, "purchase_plan.ex", plan(w, "PurchasePlan", "purchase_plans",
			`A one-time purchase. coverage "self" covers the buying account, "subtree" its subaccounts too.`, planExtra{})},
		{dir, "subscription.ex", withHeader("schema_8", w, "Subscription",
			"An account's subscription to a plan. Status and periods are what the provider last answered\n  (MishkaPay.Subscription); user_id is the auth user who subscribed.\n\n  quantity is how many members it is billed for. replaces is the subscription it took over from\n  at a provider that cannot switch plans; that one's credit_due is what its buyer gets back, and\n  credit_paid_at when they did. switching_at is set while a switch of its plan is being made.\n\n  An account has one incomplete subscription at most: the one whose checkout is open. SQLite names\n  that rule by its column and Postgres by its index, so the changeset knows both names.",
			tmpl.Vars{"SUBSCRIPTION_STATUSES": subscriptionStatuses})},
		{dir, "purchase.ex", withHeader("schema_9", w, "Purchase",
			"What an account bought once. Refunding all of its payment refunds the purchase. An account has one\n  pending purchase at most: the one whose checkout is open.",
			tmpl.Vars{"PURCHASE_STATUSES": purchaseStatuses})},
		{dir, "payment.ex", withHeader("schema_10", w, "Payment",
			"One charge or credit through a provider, for a subscription or a purchase. Its id is the\n  reference the provider echoes back.\n\n  A subscription has one for each bill (provider_invoice_id). A credit is a bill in the buyer's\n  favor, taken off later bills. credit_used is what the buyer's credit paid of a bill, next to its\n  amount, and refunded_amount how much of a charge was given back.",
			tmpl.Vars{"PAYMENT_STATUSES": paymentStatuses})},
	}
}

func GenPaymentsSchemas(d PaymentsAppData) ([]string, error) {
	return generateAll("gen_payments_schemas", schemas(d))
}
