package phoenix

// Ports generators/gen_phoenix/gen_access_tags_migration.ts: writes an auth repo migration
// registering the access tags a genfile requires (its http_controller and live auth_tags), so the
// tags exist to be granted. Regenerating reuses the entity's migration.

import (
	"os"
	"slices"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/textutil"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// genfileTags ports genfile_tags: every tag the genfile's routes and live updates require, once each.
func genfileTags(g genfile.Generator) []string {
	all, tags := []string{}, []string{}
	if c := g.Generate.HttpController; c != nil {
		all = append(all, c.AuthTags...)
	}
	if l := g.Generate.Live; l != nil {
		all = append(all, l.AuthTags...)
	}
	for _, tag := range all {
		if !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	return tags
}

// accessTagsMigrationFile ports migration_file: the entity's migration file, the one written
// before or a new timestamped one.
func accessTagsMigrationFile(dir, singleSnake string) string {
	suffix := "_register_" + singleSnake + "_access_tags.exs"
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), suffix) {
			return e.Name()
		}
	}
	return textutil.MigrationTimestamp(dir) + suffix
}

// accessTagsMigration ports migration.
func accessTagsMigration(appNameCamel, singleSnake, singleUpperCamel string, tags []string) string {
	return render("access_tags_migration", tmpl.Vars{
		"AppNameCamel":     appNameCamel,
		"singleSnake":      singleSnake,
		"singleUpperCamel": singleUpperCamel,
		`JSON.stringify(tags).replace(/,/g, ", ")`: strings.ReplaceAll(jsonString(tags), ",", ", "),
	})
}

// GenAccessTagsMigration ports gen_access_tags_migration.
func GenAccessTagsMigration(g genfile.Generator) (string, error) {
	a, n := g.App, g.Name
	tags := genfileTags(g)
	if len(tags) == 0 || !appdata.HasAuthApp(a) {
		return "", nil
	}
	return fsgen.Generate(a.AuthMigrationsDir, accessTagsMigrationFile(a.AuthMigrationsDir, n.SingleSnake),
		accessTagsMigration(a.AppNameCamel, n.SingleSnake, n.SingleUpperCamel, tags), "gen_access_tags_migration")
}
