package payments

// Ports generators/add_payments/gen_payments_plan_notices.ts.

import (
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/logx"
)

// authLogsChanges ports auth_logs_changes: whether the auth app has the admin log; one made before it does not.
func authLogsChanges(d PaymentsAppData) bool {
	return exists(filepath.Join(d.AuthLibDir, "accounts", "admin_log.ex"))
}

func GenPaymentsPlanNotices(d PaymentsAppData) ([]string, error) {
	name := "plan_notices"
	if !authLogsChanges(d) {
		name = "plan_notices_without_a_log"
		logx.Log(1, "YELLOW", "\nThis auth app has no admin log: plan changes are not logged or emailed, and the payments tests that need it are left out.\n")
	}
	return generateAll("gen_payments_plan_notices", []genFile{{d.PaymentsDir, "plan_notices.ex", render(name, vars(d))}})
}

// whenAuthLogsChanges runs a step only when the auth app has the admin log its files need.
func whenAuthLogsChanges(s step) step {
	return func(d PaymentsAppData) ([]string, error) {
		if !authLogsChanges(d) {
			return nil, nil
		}
		return s(d)
	}
}
