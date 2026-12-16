package adddb

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"unicode"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports the parts of generators/init_configs/gen_connections.ts and gen_keys.ts add_db uses.

type keyGroup struct {
	group   string
	comment []string
	keys    [][2]string
}

func jsonString(s string) string { b, _ := json.Marshal(s); return string(b) }

func groupBlock(g keyGroup) string {
	lines := []string{}
	for _, c := range g.comment {
		lines = append(lines, strings.TrimRightFunc("    # "+c, unicode.IsSpace))
	}
	keys := []string{}
	for _, k := range g.keys {
		keys = append(keys, "      "+k[0]+": "+jsonString(k[1]))
	}
	lines = append(lines, "    "+g.group+": [", strings.Join(keys, ",\n"), "    ]")
	return strings.Join(lines, "\n")
}

var databaseOptions = []string{"host", "port", "user", "password", "name", "pool_size", "ssl", "ssl_ca", "ipv6", "url"}

func blankKeys(skip string) [][2]string {
	out := [][2]string{}
	for _, o := range databaseOptions {
		if o != skip {
			out = append(out, [2]string{o, ""})
		}
	}
	return out
}

var sharedDatabaseGroup = keyGroup{
	group: "database",
	comment: []string{
		"Shared by every database (DATABASE_<OPTION>); a database's own group overrides it.",
		"No name: a shared name would merge databases on one server.",
	},
	keys: blankKeys("name"),
}

// databaseGroup: AUTH -> auth_database: [host: ""] -> AUTH_DATABASE_HOST.
func databaseGroup(envPrefix string) keyGroup {
	return keyGroup{
		group:   strings.ToLower(envPrefix) + "_database",
		comment: []string{envPrefix + "_DATABASE_<OPTION>: overrides the shared database group for this database"},
		keys:    blankKeys(""),
	}
}

var closingBracket = regexp.MustCompile(`\n\s*\]$`)

// withConnectionGroup adds a group before the type's closing bracket, unless the file has it.
func withConnectionGroup(g keyGroup) func(string) string {
	re := regexp.MustCompile(`\n\s*` + regexp.QuoteMeta(g.group) + `: \[`)
	return func(content string) string {
		if re.MatchString(content) {
			return content
		}
		trimmed := strings.TrimRightFunc(content, unicode.IsSpace)
		if loc := closingBracket.FindStringIndex(trimmed); loc != nil {
			trimmed = trimmed[:loc[0]]
		}
		return trimmed + ",\n\n" + groupBlock(g) + "\n  ]\n"
	}
}

func connectionsFile(appName, env, typ, title string, groups []keyGroup) string {
	blocks := make([]string, len(groups))
	for i, g := range groups {
		blocks[i] = groupBlock(g)
	}
	return render("connections_file", tmpl.Vars{
		"header":  render("connections_header", tmpl.Vars{"env": env, "title": title, "appCamel": names.ToUpperCamel(appName)}),
		"appName": appName,
		"type":    typ,
		"groups":  strings.Join(blocks, ",\n\n"),
	})
}

// genDatabasesConnection ports gen_connection_file(dbData, env, databasesConnection(EnvPrefix)):
// never overwrites a connections file.
func genDatabasesConnection(d DbAppData, env string) (string, error) {
	file := envConnectionFile(d.UmbrellaDir, env, "databases")
	if _, err := os.Stat(file); err == nil {
		return file, nil
	}
	content := connectionsFile(d.AppNameSnake, env, "databases", "Database", []keyGroup{sharedDatabaseGroup, databaseGroup(d.EnvPrefix)})
	return fsgen.Generate(envConnectionsDir(d.UmbrellaDir, env), "databases.exs", content, "gen_connections")
}
