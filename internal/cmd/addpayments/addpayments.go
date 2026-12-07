// Package addpayments ports commands/immutable_add_payments.ts and composite/add_payments/command.ts.
package addpayments

import (
	"fmt"

	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/payments"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

const usage = "Usage: imm_stack_install -add_payments [-quick]\nExample: imm_stack_install -add_payments"

// Run adds plans and checkout (mishka_pay) on the auth app's accounts; runs add_auth first if needed.
func Run(args []string) error {
	if len(flags.Positional(args)) > 0 {
		return fmt.Errorf("%s", usage)
	}
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	cmdutil.Quick(args, app.AppNameSnake, "add_payments")
	logx.Log(1, "GREEN", "\n\n Adding payments to "+app.AppNameSnake+"\n\n")
	err = cmdutil.Command(func() error {
		if err := payments.AddPayments(app); err != nil {
			return err
		}
		return history.Write(app.UmbrellaDir, "add_payments")
	})
	if err != nil {
		return err
	}
	logx.Log(1, "GREEN", "\n\nPayments added: subscription_plans, purchase_plans and payments in "+app.AppNameSnake+
		"_auth.\nAdd keys in config/<env>/external_service_keys/payments.exs or Infisical.\n")
	return nil
}
