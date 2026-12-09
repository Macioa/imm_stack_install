// imm_stack_install: Go port and installer for the Immutable Stack (see versions/port_main.json).
package main

import (
	"fmt"
	"os"

	"github.com/Macioa/imm_stack_install/internal/commands"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Print(commands.Usage())
		os.Exit(1)
	}
	if err := commands.Dispatch(os.Args[1], os.Args[2:]); err != nil {
		logx.Fatal(err)
	}
}
