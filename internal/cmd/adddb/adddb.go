// Package adddb ports commands/immutable_add_db.ts and composite/add_db/command.ts.
package adddb

import (
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	gen "github.com/Macioa/imm_stack_install/internal/gen/adddb"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

const UsageLine = "-add_db <name> [-time_series] [-vector] [-quick]   Add a database: <app>_<name>_db holding <App>.<Name>Repo"

var usage = []string{
	"Usage: immutable -add_db <name> [-time_series] [-vector] [-quick]",
	"Example: immutable -add_db events -time_series      # <app>_events_db holding <App>.EventsRepo",
	"Example: immutable -add_db search -vector",
	"Example: immutable -add_db analytics -time_series -vector",
}

func Run(args []string) error {
	pos := flags.Positional(args)
	if len(pos) == 0 || pos[0] == "" {
		return components.Usage(usage)
	}
	name := components.ToSnakeName(pos[0])
	if name == "" {
		return components.Usage(usage)
	}
	aspects := flags.Parse(args).Aspects
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	d := gen.AppData(app, name, aspects)
	if err := cmdutil.NameInUse([]string{d.DbDir}, "Database", name); err != nil {
		return err
	}
	cmdutil.Quick(args, app.AppNameSnake, "add_db")
	logx.Log(1, "GREEN", "\n\n Adding database "+d.OtpApp+"\n\n")
	err = cmdutil.Command(func() error {
		if err := gen.AddDb(app, name, gen.Options{Aspects: aspects}); err != nil {
			return err
		}
		return history.Write(app.UmbrellaDir, "add_db_"+name)
	})
	if err != nil {
		return err
	}
	logx.Log(1, "GREEN", "\n\nDatabase added: "+d.OtpApp+" holding "+d.Repo+".\nRun mix deps.get, then mix ecto.create && mix ecto.migrate.\n")
	return nil
}
