package adddb

import (
	"fmt"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/initdocker"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

// Ports composite/add_db/index.ts.

// Options mirrors AddDbOptions.
type Options struct {
	Aspects []string
	// UsedBy: umbrella app dirs that use the database; they depend on it and start it.
	UsedBy []string
	// SkipMovePackages: the caller moves packages to config :imm_dep_manager itself (add_auth).
	SkipMovePackages bool
}

func checkAspects(a appdata.AppData, aspects []string) error {
	unknown := []string{}
	for _, x := range aspects {
		known := false
		for _, k := range DbAspects {
			known = known || k == x
		}
		if !known {
			unknown = append(unknown, x)
		}
	}
	if len(unknown) > 0 {
		return fmt.Errorf("Unknown database aspect: %s. Known: %s", strings.Join(unknown, ", "), strings.Join(DbAspects, ", "))
	}
	if len(aspects) > 0 && a.Database == "sqlite" {
		return fmt.Errorf("-%s needs Postgres; SQLite projects support standard databases only", strings.Join(aspects, " -"))
	}
	return nil
}

func wrap(fn func() error) cmdutil.Step { return func() (string, error) { return "", fn() } }

// AddDb ports add_db: a database as its own umbrella app and component, <app>_<name>_db holding
// <App>.<Name>Repo. Running it again over the same project adds only what is missing.
func AddDb(a appdata.AppData, name string, o Options) error {
	if err := checkAspects(a, o.Aspects); err != nil {
		return err
	}
	d := AppData(a, name, o.Aspects)
	with := ""
	if len(o.Aspects) > 0 {
		with = " with " + strings.Join(o.Aspects, ", ")
	}
	logx.Log(2, "BLUE", "\nAdding database "+d.OtpApp+" ("+d.Repo+")"+with+"...")

	gens := []cmdutil.Step{
		func() (string, error) { return AddDbMixExs(d) },
		func() (string, error) { return AddDbApplication(d) },
		func() (string, error) { return AddDbRepo(d) },
		wrap(func() error { return AddDbProjectFiles(d) }),
		wrap(func() error { return AddDbAspectMigrations(d) }),
	}
	if d.Main {
		gens = append(gens, func() (string, error) { return AddDbDataCase(d) })
	}
	for _, aspect := range o.Aspects {
		fn := AddDbTimeSeriesAdapter
		if aspect == "vector" {
			fn = AddDbVectorAdapter
		}
		gens = append(gens, wrap(func() error { return fn(d) }))
	}
	if err := cmdutil.Parallel(gens...); err != nil {
		return err
	}
	if err := cmdutil.Sequence(
		func() (string, error) { return InjectDbConfigRoot(d) },
		func() (string, error) { return InjectDbComponent(d) },
	); err != nil {
		return err
	}
	users := append([]string{}, o.UsedBy...)
	if d.Main {
		users = append([]string{d.LibDir}, users...)
	}
	injs := []cmdutil.Step{
		func() (string, error) { return InjectDbToUmbrellaMix(d) },
		wrap(func() error { return InjectDbEnvConfigs(d) }),
		func() (string, error) { return InjectDbRuntimeConfig(d) },
		wrap(func() error { return InjectDbConnections(d) }),
	}
	for _, dir := range users {
		injs = append(injs, func() (string, error) { return InjectDbDep(d, dir) })
	}
	if err := cmdutil.Parallel(injs...); err != nil {
		return err
	}
	if d.Main {
		if err := InjectMainDbExtras(d); err != nil {
			return err
		}
	}
	if !o.SkipMovePackages {
		if _, err := components.InjectPackagesToDepManager(a); err != nil {
			return err
		}
	}
	if err := initdocker.SyncDocker(a); err != nil {
		return err
	}
	logx.Log(2, "GREEN", "\nDatabase "+d.OtpApp+" added.")
	return nil
}
