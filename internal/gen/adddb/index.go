package adddb

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/add_db/index.ts: the database's own umbrella app.

// generateOnce ports generateFileOnce: an existing file is left alone.
var generateOnce = fsgen.GenerateOnce

func AddDbMixExs(d DbAppData) (string, error) {
	db := dbFor(d.Database)
	scrivener := ""
	if d.Main {
		scrivener = "\n      {:scrivener, \"~> 2.7\"},\n      {:scrivener_ecto, \"~> 3.1\"},"
	}
	content := render("mix_exs", tmpl.Vars{
		"OtpAppCamel": d.OtpAppCamel, "OtpApp": d.OtpApp, "scrivener": scrivener,
		"ectoSql": db.ectoSql, "deps": db.deps, "PrivDir": d.PrivDir,
	})
	return generateOnce(d.DbDir, "mix.exs", content, "add_db_mix_exs")
}

func AddDbApplication(d DbAppData) (string, error) {
	content := render("application", tmpl.Vars{"OtpAppCamel": d.OtpAppCamel, "Repo": d.Repo, "OtpApp": d.OtpApp})
	return generateOnce(filepath.Join(d.DbDir, "lib", d.OtpApp), "application.ex", content, "add_db_application")
}

func AddDbRepo(d DbAppData) (string, error) {
	scrivener := ""
	if d.Main {
		scrivener = "\n  use Scrivener\n"
	}
	content := render("repo", tmpl.Vars{"Repo": d.Repo, "OtpApp": d.OtpApp, "adapter": dbFor(d.Database).adapter, "scrivener": scrivener})
	return generateOnce(filepath.Join(d.DbDir, "lib", d.AppNameSnake), d.RepoFile, content, "add_db_repo")
}

func AddDbProjectFiles(d DbAppData) error {
	priv := filepath.Join(d.DbDir, d.PrivDir)
	return cmdutil.Parallel(
		func() (string, error) {
			return generateOnce(d.DbDir, ".formatter.exs", render("formatter", nil), "add_db_formatter")
		},
		func() (string, error) {
			return generateOnce(d.DbDir, ".gitignore", render("gitignore", nil), "add_db_gitignore")
		},
		func() (string, error) {
			return generateOnce(filepath.Join(priv, "migrations"), ".formatter.exs", render("migrations_formatter", nil), "add_db_migrations_formatter")
		},
		func() (string, error) {
			return generateOnce(priv, "seeds.exs", render("seeds", tmpl.Vars{"PrivDir": d.PrivDir}), "add_db_seeds")
		},
	)
}

type extension struct{ extension, module, version string }

var extensions = map[string]extension{
	"time_series": {"timescaledb", "EnableTimeSeries", "20000101000001"},
	"vector":      {"vector", "EnableVector", "20000101000002"},
}

// writeAspectMigration: the migration that enables the aspect's Postgres extension.
func writeAspectMigration(d DbAppData, aspect, dir string) (string, error) {
	e := extensions[aspect]
	raise := ""
	if aspect != "time_series" {
		raise = render("aspect_raise", tmpl.Vars{"extension": e.extension, "EnvPrefix": d.EnvPrefix})
	}
	up := render("aspect_up", tmpl.Vars{"extension": e.extension, "raiseUnlessOptionalTimescaleFallsBackToDateBin": raise})
	content := render("aspect_migration", tmpl.Vars{"Repo": d.Repo, "module": e.module, "up": up, "extension": e.extension})
	return generateOnce(dir, e.version+"_enable_"+aspect+".exs", content, "add_db_aspect_migration")
}

// addDbAspectMigration: once per database, first among the migrations.
func addDbAspectMigration(d DbAppData, aspect string) (string, error) {
	dir := filepath.Join(d.DbDir, d.PrivDir, "migrations")
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), "_enable_"+aspect+".exs") {
			return "", nil
		}
	}
	return writeAspectMigration(d, aspect, dir)
}

func AddDbAspectMigrations(d DbAppData) error {
	steps := []cmdutil.Step{}
	for _, aspect := range d.Aspects {
		steps = append(steps, func() (string, error) { return addDbAspectMigration(d, aspect) })
	}
	return cmdutil.Parallel(steps...)
}

// AddDbDataCase: the main database's test case, where phx.new would have put it.
func AddDbDataCase(d DbAppData) (string, error) {
	content := render("data_case", tmpl.Vars{"AppNameCamel": d.AppNameCamel, "Repo": d.Repo})
	return generateOnce(filepath.Join(d.LibDir, "test/support"), "data_case.ex", content, "add_db_data_case")
}
