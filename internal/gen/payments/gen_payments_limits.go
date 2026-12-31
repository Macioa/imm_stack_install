package payments

// Ports generators/add_payments/gen_payments_limits.ts.

import (
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/logx"
)

// authAsksForLimits: an auth app made before member limits lets anyone in, so the tests of that do
// not apply to it.
func authAsksForLimits(d PaymentsAppData) bool {
	return exists(filepath.Join(d.AuthLibDir, "accounts", "member_limit.ex"))
}

func GenPaymentsLimits(d PaymentsAppData) ([]string, error) {
	enforced := authAsksForLimits(d)
	files := []genFile{{d.PaymentsDir, "limits.ex", render("limits", vars(d))}}
	if enforced && authLogsChanges(d) {
		files = append(files, genFile{d.TestDir, "limits_test.exs", render("limits_test", vars(d))})
	}
	if !enforced {
		logx.Log(1, "YELLOW", "\nThis auth app does not ask for plan limits: checkout and switching check a plan's member limit, adding a member does not.\n")
	}
	return generateAll("gen_payments_limits", files)
}
