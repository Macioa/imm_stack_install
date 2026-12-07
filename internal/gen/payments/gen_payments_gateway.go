package payments

// Ports generators/add_payments/gen_payments_gateway.ts.

import (
	"path/filepath"
)

func GenPaymentsGateway(d PaymentsAppData) ([]string, error) {
	dir, v := d.PaymentsDir, vars(d)
	gatewayDir := filepath.Join(dir, "gateway")
	return generateAll("gen_payments_gateway", []genFile{
		{dir, "gateway.ex", render("gateway", v)},
		{gatewayDir, "mishka_pay.ex", render("mishka_gateway", v)},
		{gatewayDir, "fake.ex", render("fake_gateway", v)},
		{dir, "keys.ex", render("keys", v)},
		{dir, "webhook_listener.ex", render("listener", v)},
	})
}
