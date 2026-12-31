// Package adddb ports generators/add_db, injectors/add_db and composite/add_db, plus the parts of
// utils/db_names.ts, utils/database.ts, utils/config_paths.ts and
// generators/init_configs/gen_connections.ts they use.
package adddb

import (
	"embed"
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	dbn "github.com/Macioa/imm_stack_install/internal/db"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

//go:embed templates/*.tmpl
var templates embed.FS

func render(name string, vars tmpl.Vars) string {
	raw, err := templates.ReadFile("templates/" + name + ".tmpl")
	if err != nil {
		panic(err)
	}
	return tmpl.Must(string(raw), vars)
}

// DbAspects ports DB_ASPECTS.
var DbAspects = dbn.Aspects

// DbNames and DbAppData are utils/db_names.ts, ported in the shared internal/db.
type (
	DbNames   = dbn.Names
	DbAppData = dbn.AppData
)

// AppData ports dbAppData.
func AppData(a appdata.AppData, name string, aspects []string) DbAppData {
	return dbn.DbAppData(a, name, aspects)
}

// --- utils/database.ts (beta fields the shared internal/db does not carry yet) ---

type database struct {
	adapter, deps, ectoSql, authRepoTuning, testPoolSize string
	connection                                           func(name string) string
}

var databases = map[string]database{
	"postgres": {
		adapter:      "Ecto.Adapters.Postgres",
		ectoSql:      "~> 3.14",
		testPoolSize: "System.schedulers_online() * 2",
		connection: func(name string) string {
			return "username: \"postgres\",\n  password: \"postgres\",\n  hostname: \"localhost\",\n  database: \"" + name + "\","
		},
	},
	"sqlite": {
		adapter: "if(Mix.env() in [:dev, :test], do: Ecto.Adapters.SQLite3, else: Ecto.Adapters.Postgres)",
		deps:    "\n      {:ecto_sqlite3, \"~> 0.27\"},",
		ectoSql: "~> 3.15",
		// A test must wait for the last one's rollback: SQLite refuses its first insert until then
		testPoolSize:   "1",
		authRepoTuning: "journal_mode: :wal,\n  foreign_keys: :on,\n  busy_timeout: 5_000,\n  default_transaction_mode: :immediate,\n  ",
		connection: func(name string) string {
			return "database: Path.expand(\"../../" + name + ".db\", __DIR__),"
		},
	},
}

func dbFor(d string) database {
	if d == "sqlite" {
		return databases["sqlite"]
	}
	return databases["postgres"]
}

// --- utils/config_paths.ts ---

var configEnvs = []string{"dev", "test", "prod", "docker"}

func envConfigFile(umbrella, env string) string {
	return filepath.Join(umbrella, "config", env, "config.exs")
}

func envConnectionsDir(umbrella, env string) string {
	return filepath.Join(umbrella, "config", env, "connections")
}

func envConnectionFile(umbrella, env, typ string) string {
	return filepath.Join(envConnectionsDir(umbrella, env), typ+".exs")
}
