package payments

// Ports injectors/add_payments/billing_panel.ts: the Billing section of the account window that
// add_auth wrote. A window that was changed or comes from an older version is left as it is, and
// the user is told.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

type panelEdit struct {
	anchor *regexp.Regexp
	added  string
}

// billingPanelEdits: each place the window names its sections, and what Billing adds after it. It is
// for the account's admins, and for who has no active account left: they cancel a disabled one's
// plan there.
var billingPanelEdits = []panelEdit{
	{regexp.MustCompile(`\n  ApartmentOutlined,\n`), "  CreditCardOutlined,\n"},
	{regexp.MustCompile(`\nimport \{ AccessPanel \} from "\./AccessPanel";\n`), "import { BillingPanel } from \"../../billing/BillingPanel\";\n"},
	{regexp.MustCompile(`\n  \| "account-security"\n`), "  | \"billing\"\n"},
	{regexp.MustCompile(`\nconst navigation = \(isAdmin: boolean`), ", paysHere: boolean"},
	{regexp.MustCompile(`\n *\{ key: "team", icon: <TeamOutlined />, label: "Team" \},\n`), `      ...(paysHere
        ? [{ key: "billing", icon: <CreditCardOutlined />, label: "Billing" }]
        : []),
`},
	{regexp.MustCompile(`\n *isAdmin = !!useSelector\(selectCurrentAccount\)\?\.admin,\n`), `    hasAccount = !!useSelector(selectCurrentAccount),
    paysHere = isAdmin || !hasAccount,
`},
	{regexp.MustCompile(`\n *section = adminOnly\.includes\(chosen\) && !isAdmin`), ` || (chosen === "billing" && !paysHere)`},
	{regexp.MustCompile(`\n *items=\{navigation\(isAdmin`), ", paysHere"},
	{regexp.MustCompile(`\n  access: AccessPanel,\n`), "  billing: BillingPanel,\n"},
}

// withBilling applies every edit in order, or reports false when an anchor is missing.
func withBilling(content string) (string, bool) {
	for _, e := range billingPanelEdits {
		if !e.anchor.MatchString(content) {
			return "", false
		}
	}
	for _, e := range billingPanelEdits {
		if at := e.anchor.FindStringIndex(content); at != nil {
			content = content[:at[1]] + e.added + content[at[1]:]
		}
	}
	return content, true
}

func AddPaymentsBillingPanel(d PaymentsAppData) ([]string, error) {
	file := filepath.Join(d.AuthAccountUiDir, "AccountModal.tsx")
	// A file an earlier step queued is formatted first: the anchors expect formatted code
	if err := fsgen.FormatPending([]string{file}); err != nil {
		return nil, err
	}
	raw, _ := os.ReadFile(file)
	content := string(raw)
	if content == "" || strings.Contains(content, "BillingPanel") {
		return nil, nil
	}
	edited, ok := withBilling(content)
	if !ok {
		logx.Log(1, "YELLOW", "\nThe account window has no Billing section yet: add BillingPanel to "+file+"\n")
		return nil, nil
	}
	if err := os.WriteFile(file, []byte(edited), 0o644); err != nil {
		return nil, err
	}
	fsgen.Track(file, "add_payments_billing_panel")
	return []string{file}, nil
}
