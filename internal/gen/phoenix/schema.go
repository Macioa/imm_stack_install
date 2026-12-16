package phoenix

// Ports generators/gen_phoenix/phx_gen_schema.ts: writes a generator's Ecto schema and its
// create-table migration directly, mirroring Phoenix's phx.gen.schema templates.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

type schemaField struct{ name, typ string }

type schemaOptions struct {
	binaryId      bool
	timestampType string
	tenantRepo    string
}

// tenantSchema ports tenant_schema: a tenant entity's account is set from the request by the
// repo, never cast from its params. Returns the field, the changeset steps and the marker.
func tenantSchema(singular string, o schemaOptions) (string, string, string) {
	if o.tenantRepo == "" {
		return "", "", ""
	}
	return "\n    field :account_id, :binary_id",
		"\n    |> put_change(:account_id, " + singular + ".account_id || " + o.tenantRepo + ".get_account_id())" +
			"\n    |> validate_required([:account_id], message: \"is required; sign in to an account (account_id in the access token)\")",
		"\n  @doc false\n  def __tenant__, do: true\n"
}

var camelizeRe = regexp.MustCompile(`(^|_)([a-z0-9])`)

// camelize is Macro.camelize: order_items -> OrderItems.
func camelize(snake string) string {
	return camelizeRe.ReplaceAllStringFunc(snake, func(m string) string {
		return strings.ToUpper(strings.TrimPrefix(m, "_"))
	})
}

// ectoType: json is not an Ecto type, map is; an array names its inner type.
func ectoType(t string) string {
	if inner := genfile.ArrayInner(t); inner != "" {
		return "array<" + ectoType(inner) + ">"
	}
	if t == "json" {
		return "map"
	}
	return t
}

// schemaType is Schema.schema_type.
func schemaType(t string) string {
	if inner := genfile.ArrayInner(t); inner != "" {
		return "{:array, " + schemaType(inner) + "}"
	}
	switch t {
	case "text":
		return ":string"
	case "uuid":
		return "Ecto.UUID"
	}
	return ":" + t
}

// migrationType is Schema.type_for_migration.
func migrationType(t string) string {
	if inner := genfile.ArrayInner(t); inner != "" {
		return "{:array, :" + inner + "}"
	}
	return ":" + t
}

var (
	timestampTypeRe = regexp.MustCompile(`timestamp_type:\s*:(\w+)`)
	binaryIdRe      = regexp.MustCompile(`binary_id:\s*true`)
)

// readSchemaOptions reads the web app's `config :<web>, generators: [...]`.
func readSchemaOptions(umbrellaDir, webLib string) schemaOptions {
	raw, _ := os.ReadFile(filepath.Join(umbrellaDir, "config/config.exs"))
	gens := ""
	re := regexp.MustCompile(`config :` + regexp.QuoteMeta(webLib) + `,\s*generators: \[([^\]]*)\]`)
	if m := re.FindStringSubmatch(string(raw)); m != nil {
		gens = m[1]
	}
	o := schemaOptions{binaryId: binaryIdRe.MatchString(gens), timestampType: "naive_datetime"}
	if m := timestampTypeRe.FindStringSubmatch(gens); m != nil {
		o.timestampType = m[1]
	}
	return o
}

func fieldDefault(t string, migration bool) string {
	switch {
	case t != "boolean":
		return ""
	case migration:
		return ", default: false, null: false"
	}
	return ", default: false"
}

func timestamps(o schemaOptions) string {
	if o.timestampType == "naive_datetime" {
		return "timestamps()"
	}
	return "timestamps(type: :" + o.timestampType + ")"
}

// atoms lists field names; required drops map fields (Schema.required_fields).
func atoms(fields []schemaField, required bool) string {
	out := []string{}
	for _, f := range fields {
		if !(required && f.typ == "map") {
			out = append(out, ":"+f.name)
		}
	}
	return strings.Join(out, ", ")
}

// schemaContent ports priv/templates/phx.gen.schema/schema.ex.eex.
func schemaContent(module, table string, fields []schemaField, o schemaOptions) string {
	parts := strings.Split(module, ".")
	singular := underscore(parts[len(parts)-1])
	tenantField, tenantChange, tenantMarker := tenantSchema(singular, o)
	primaryKey := ""
	if o.binaryId {
		primaryKey = "\n  @primary_key {:id, :binary_id, autogenerate: true}\n  @foreign_key_type :binary_id"
	}
	lines := []string{}
	for _, f := range fields {
		lines = append(lines, "    field :"+f.name+", "+schemaType(f.typ)+fieldDefault(f.typ, false))
	}
	return "defmodule " + module + " do\n  use Ecto.Schema\n  import Ecto.Changeset\n" + primaryKey +
		"\n  schema \"" + table + "\" do\n" + strings.Join(lines, "\n") + tenantField + "\n\n    " + timestamps(o) +
		"\n  end\n\n  @doc false\n  def changeset(" + singular + ", attrs) do\n    " + singular +
		"\n    |> cast(attrs, [" + atoms(fields, false) + "])\n    |> validate_required([" + atoms(fields, true) + "])" + tenantChange +
		"\n  end\n" + tenantMarker + "end\n"
}

// migrationContent ports priv/templates/phx.gen.schema/migration.exs.eex.
func migrationContent(repo, table string, fields []schemaField, o schemaOptions) string {
	primaryKey, tableOpts := "", ""
	if o.binaryId {
		primaryKey, tableOpts = "      add :id, :binary_id, primary_key: true\n", ", primary_key: false"
	}
	account, accountIndex := "", ""
	if o.tenantRepo != "" {
		account, accountIndex = "\n      add :account_id, :binary_id, null: false", "\n\n    create index(:"+table+", [:account_id])"
	}
	lines := []string{}
	for _, f := range fields {
		lines = append(lines, "      add :"+f.name+", "+migrationType(f.typ)+fieldDefault(f.typ, true))
	}
	return "defmodule " + repo + ".Migrations.Create" + camelize(table) + " do\n  use Ecto.Migration\n\n  def change do\n    create table(:" +
		table + tableOpts + ") do\n" + primaryKey + strings.Join(lines, "\n") + account + "\n\n      " + timestamps(o) + "\n    end" + accountIndex + "\n  end\nend\n"
}

// GenSchema ports gen_schema: writes the schema and migration unless the schema is kept.
func GenSchema(g genfile.Generator, types genfile.Types) (string, error) {
	if SchemaExists(g) {
		logx.Log(2, "YELLOW", "Schema "+g.Generate.Schema+" already exists, keeping it and its migration. Add a migration for any field changes.")
		return "", nil
	}
	fields := []schemaField{}
	if t := firstType(types, "Schema", "ImmutableGlobal"); t != nil {
		for _, f := range t.EX {
			fields = append(fields, schemaField{f.Key, ectoType(f.Value)})
		}
	}
	name, table := g.Generate.Schema, g.Generate.DatabaseTable
	o := readSchemaOptions(g.App.UmbrellaDir, g.Target.WebLib)
	if g.Tenant {
		o.tenantRepo = g.Target.Db.Repo
	}
	logx.Log(2, "BLUE", "Generating Phoenix Schema and Migrations for "+name)
	a, err := fsgen.Generate(filepath.Dir(schemaFile(g)), underscore(name)+".ex",
		schemaContent(g.App.AppNameCamel+"."+name, table, fields, o), "gen_schema")
	if err != nil {
		return a, err
	}
	stamp := time.Now().UTC().Format("20060102150405")
	b, err := fsgen.Generate(g.Target.MigrationDir, stamp+"_create_"+table+".exs",
		migrationContent(g.Target.Db.Repo, table, fields, o), "gen_schema_migration")
	return a + b, err
}
