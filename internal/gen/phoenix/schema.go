package phoenix

// Ports generators/gen_phoenix/phx_gen_schema.ts: writes a generator's Ecto schema and its
// create-table migration directly, mirroring Phoenix's phx.gen.schema templates.

import (
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/textutil"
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

func fieldDefault(t string, migration bool) string {
	switch {
	case t != "boolean":
		return ""
	case migration:
		return ", default: false, null: false"
	}
	return ", default: false"
}

// isRequired ports is_required (Schema.required_fields): map fields are optional.
func isRequired(t string) bool { return ectoType(t) != "map" }

// invalidWhenMissing ports invalid_when_missing: whether a row without this field is invalid. A
// required field with a default is never missing.
func invalidWhenMissing(t string) bool { return isRequired(t) && fieldDefault(t, false) == "" }

func timestamps(o schemaOptions) string {
	if o.timestampType == "naive_datetime" {
		return "timestamps()"
	}
	return "timestamps(type: :" + o.timestampType + ")"
}

func embeddedFields(fields []schemaField) []schemaField {
	out := []schemaField{}
	for _, f := range fields {
		if f.typ == "embedded" {
			out = append(out, f)
		}
	}
	return out
}

func schemaUse(fields []schemaField) string {
	if len(embeddedFields(fields)) > 0 {
		return "ImmEmbed.Schema"
	}
	return "Ecto.Schema"
}

// atoms lists field names; required keeps only the required ones (Schema.required_fields).
func atoms(fields []schemaField, required bool) string {
	out := []string{}
	for _, f := range fields {
		if !required || isRequired(f.typ) {
			out = append(out, ":"+f.name)
		}
	}
	return strings.Join(out, ", ")
}

// specType ports spec_type: genfile type -> the Elixir typespec of the value a schema field holds.
func specType(t string) string {
	if inner := genfile.ArrayInner(t); inner != "" {
		return "[" + specType(inner) + "]"
	}
	switch t {
	case "integer", "id":
		return "integer()"
	case "float":
		return "float()"
	case "decimal":
		return "Decimal.t()"
	case "string", "text", "embedded":
		return "String.t()"
	case "binary":
		return "binary()"
	case "boolean":
		return "boolean()"
	case "date":
		return "Date.t()"
	case "time":
		return "Time.t()"
	case "naive_datetime":
		return "NaiveDateTime.t()"
	case "utc_datetime":
		return "DateTime.t()"
	case "uuid", "binary_id":
		return "Ecto.UUID.t()"
	case "map", "json":
		return "map()"
	}
	return "term()"
}

// schemaTypespec ports schema_typespec: the schema's @type t, its id, fields, tenant account and
// timestamps, each nil until loaded.
func schemaTypespec(fields []schemaField, o schemaOptions) string {
	stamp := specType(strings.TrimSuffix(o.timestampType, "_usec"))
	typed := []schemaField{{"id", "id"}}
	if o.binaryId {
		typed[0].typ = "binary_id"
	}
	typed = append(typed, fields...)
	if o.tenantRepo != "" {
		typed = append(typed, schemaField{"account_id", "binary_id"})
	}
	members := []string{}
	for _, f := range typed {
		members = append(members, "          "+f.name+": "+specType(f.typ)+" | nil")
	}
	members = append(members, "          inserted_at: "+stamp+" | nil", "          updated_at: "+stamp+" | nil")
	return "\n  @type t :: %__MODULE__{\n" + strings.Join(members, ",\n") + "\n        }\n"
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
	return "defmodule " + module + " do\n  use " + schemaUse(fields) + "\n  import Ecto.Changeset\n" + primaryKey +
		"\n" + schemaTypespec(fields, o) +
		"\n  schema \"" + table + "\" do\n" + strings.Join(lines, "\n") + tenantField + "\n\n    " + timestamps(o) +
		"\n  end\n\n  @doc false\n  def changeset(" + singular + ", attrs) do\n    " + singular +
		"\n    |> cast(attrs, [" + atoms(fields, false) + "])\n    |> validate_required([" + atoms(fields, true) + "])" + tenantChange +
		"\n  end\n" + tenantMarker + "end\n"
}

func migrationField(f schemaField) string {
	if f.typ == "embedded" {
		return "      add_embedded :" + f.name
	}
	return "      add :" + f.name + ", " + migrationType(f.typ) + fieldDefault(f.typ, true)
}

func migrationFields(fields []schemaField) string {
	lines := []string{}
	for _, f := range fields {
		lines = append(lines, migrationField(f))
	}
	return strings.Join(lines, "\n")
}

func embeddedImports(fields []schemaField) string {
	if len(embeddedFields(fields)) > 0 {
		return "\n  import ImmEmbed.Migration\n"
	}
	return ""
}

func embeddedIndexes(table string, fields []schemaField) string {
	out := ""
	for _, f := range embeddedFields(fields) {
		out += "\n\n    embedded_indexes(:" + table + ", :" + f.name + ")"
	}
	return out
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
	return "defmodule " + repo + ".Migrations.Create" + names.Camelize(table) + " do\n  use Ecto.Migration\n" + embeddedImports(fields) +
		"\n  def change do\n    create table(:" + table + tableOpts + ") do\n" + primaryKey + migrationFields(fields) + account +
		"\n\n      " + timestamps(o) + "\n    end" + accountIndex + embeddedIndexes(table, fields) + "\n  end\nend\n"
}

// targetSchemaOptions: the target's SchemaOptions, plus the repo of a tenant entity.
func targetSchemaOptions(g genfile.Generator) schemaOptions {
	o := schemaOptions{binaryId: g.Target.SchemaOptions.BinaryId, timestampType: g.Target.SchemaOptions.TimestampType}
	if g.Tenant {
		o.tenantRepo = g.Target.Db.Repo
	}
	return o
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
	o := targetSchemaOptions(g)
	logx.Log(2, "BLUE", "Generating Phoenix Schema and Migrations for "+name)
	a, err := fsgen.Generate(filepath.Dir(schemaFile(g)), underscore(name)+".ex",
		schemaContent(g.App.AppNameCamel+"."+name, table, fields, o), "gen_schema")
	if err != nil {
		return a, err
	}
	b, err := fsgen.Generate(g.Target.MigrationDir, textutil.MigrationTimestamp(g.Target.MigrationDir)+"_create_"+table+".exs",
		migrationContent(g.Target.Db.Repo, table, fields, o), "gen_schema_migration")
	return a + b, err
}
