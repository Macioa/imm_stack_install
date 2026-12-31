package payments

// Ports generators/add_payments/gen_payments_billing_ui.ts: the account window's Billing panel.

import (
	"path/filepath"
)

func GenPaymentsBillingUi(d PaymentsAppData) ([]string, error) {
	dir := filepath.Join(d.TypescriptDir, "components", "billing")
	return generateAll("gen_payments_billing_ui", []genFile{
		{dir, "planText.ts", render("ui_plan_text", nil)},
		{dir, "CurrentPlan.tsx", render("ui_current_plan", nil)},
		{dir, "CancelPlan.tsx", render("ui_cancel_plan", nil)},
		{dir, "DisabledPlans.tsx", render("ui_disabled_plans", nil)},
		{dir, "PlanPicker.tsx", render("ui_plan_picker", nil)},
		{dir, "SwitchPlanModal.tsx", render("ui_switch_plan_modal", nil)},
		{dir, "PaymentHistory.tsx", render("ui_payment_history", nil)},
		{dir, "OpenPayment.tsx", render("ui_open_payment", nil)},
		{dir, "BillingPanel.tsx", render("ui_billing_panel", nil)},
		{dir, "BillingPanel.test.tsx", render("ui_billing_panel_test", nil)},
		{dir, "billing.css", render("ui_billing_styles", nil)},
	})
}
