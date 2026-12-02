// Package db ports utils/database.ts (the parts post-init commands use).
package db

type DB struct {
	// AuthRepoTuning is the repo options ithibati needs beyond the connection.
	AuthRepoTuning string
	connection     func(name, hostname string) string
}

// Connection mirrors connection(name, hostname = `"localhost"`).
func (d DB) Connection(name string, hostname ...string) string {
	h := `"localhost"`
	if len(hostname) > 0 {
		h = hostname[0]
	}
	return d.connection(name, h)
}

var postgres = DB{
	connection: func(name, host string) string {
		return "username: \"postgres\",\n  password: \"postgres\",\n  hostname: " + host + ",\n  database: \"" + name + "\","
	},
}

var sqlite = DB{
	AuthRepoTuning: "journal_mode: :wal,\n  foreign_keys: :on,\n  busy_timeout: 5_000,\n  default_transaction_mode: :immediate,\n  ",
	connection: func(name, _ string) string {
		return "database: Path.expand(\"../../" + name + ".db\", __DIR__),"
	},
}

func For(database string) DB {
	if database == "sqlite" {
		return sqlite
	}
	return postgres
}
