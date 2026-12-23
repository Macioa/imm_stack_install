package phoenix

// Ports generators/gen_phoenix/gen_embedded_setup.ts: writes what a database needs once before
// its first imm_embed `embedded` column, the repo's Postgrex types module and the migration that
// runs ImmEmbed.Migration.setup/0.

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

const embeddedSetupVersion = "20000101000003"

// postgrexTypesModule ports postgrexTypesModule.
func postgrexTypesModule(repo string) string { return repo + ".PostgrexTypes" }

// embeddedRepoDir ports repoDir: the folder named after the repo's file, next to it.
func embeddedRepoDir(g genfile.Generator) string {
	d := g.Target.Db
	return filepath.Join(d.DbDir, "lib", g.App.AppNameSnake, strings.TrimSuffix(d.RepoFile, ".ex"))
}

// hasSetupMigration ports has_setup_migration.
func hasSetupMigration(dir string) bool {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), "_setup_embedded.exs") {
			return true
		}
	}
	return false
}

// HasEmbedded ports has_embedded (composite/gen_phoenix): whether the schema has an `embedded` field.
func HasEmbedded(types genfile.Types) bool {
	t := firstType(types, "Schema", "ImmutableGlobal")
	if t == nil {
		return false
	}
	for _, f := range t.EX {
		if f.Value == "embedded" {
			return true
		}
	}
	return false
}

// GenEmbeddedSetup ports gen_embedded_setup.
func GenEmbeddedSetup(g genfile.Generator) (string, error) {
	repo, migrations := g.Target.Db.Repo, g.Target.MigrationDir
	a, err := fsgen.GenerateOnce(embeddedRepoDir(g), "postgrex_types.ex",
		render("embedded_postgrex_types", tmpl.Vars{"postgrexTypesModule(repo)": postgrexTypesModule(repo)}), "gen_embedded_setup")
	if err != nil || hasSetupMigration(migrations) {
		return a, err
	}
	b, err := fsgen.GenerateOnce(migrations, embeddedSetupVersion+"_setup_embedded.exs",
		render("embedded_setup_migration", tmpl.Vars{"repo": repo}), "gen_embedded_setup")
	return a + b, err
}
