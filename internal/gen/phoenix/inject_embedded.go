package phoenix

// Ports injectors/gen_phoenix/inject_embedded.ts: wires imm_embed into a genfile's database the
// first time an entity has an `embedded` field. The imm_embed dep in the database app, its repo's
// Postgrex types, the Hugging Face key in every env's external_service_keys/embedding.exs and the
// Torus token (HUGGINGFACE_API_KEY) set in runtime.exs.
//
// keysHeader, groupBlock, keysFile, genKeyFile and genCategoryKeys port the part of
// generators/init_configs/gen_keys.ts it uses.

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/configpaths"
	"github.com/Macioa/imm_stack_install/internal/db"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/injshared"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

const embeddedCaller = "inject_embedded"

// keyGroup ports KeyGroup: each key is the setting <GROUP>_<KEY>, e.g. email.api_key -> EMAIL_API_KEY.
type keyGroup struct {
	group   string
	comment []string
	keys    [][2]string
}

// keyCategory ports KeyCategory.
type keyCategory struct {
	category, title string
	groups          []keyGroup
}

var embeddingKeys = keyCategory{"embedding", "Embedding", []keyGroup{{
	"huggingface",
	[]string{"Hugging Face token for imm_embed's default embedder (embedded fields)."},
	[][2]string{{"api_key", ""}},
}}}

func keysHeader(appName, env, title string) string {
	return render("keys_header", tmpl.Vars{"title": title, "env": env, "toUpperCamel(appName)": names.ToUpperCamel(appName)})
}

func groupBlock(g keyGroup) string {
	lines, keys := []string{}, []string{}
	for _, line := range g.comment {
		lines = append(lines, strings.TrimRight("    # "+line, " \t\r\n"))
	}
	for _, k := range g.keys {
		keys = append(keys, "      "+k[0]+": "+jsonString(k[1]))
	}
	return strings.Join(append(lines, "    "+g.group+": [", strings.Join(keys, ",\n"), "    ]"), "\n")
}

func keysFile(appName, env string, c keyCategory) string {
	blocks := make([]string, len(c.groups))
	for i, g := range c.groups {
		blocks[i] = groupBlock(g)
	}
	return keysHeader(appName, env, c.title) + "\nconfig :" + appName + ", :keys,\n  " + c.category + ": [\n" +
		strings.Join(blocks, ",\n\n") + "\n  ]\n"
}

// genKeyFile ports gen_key_file: never overwrite a keys file, it may already hold pasted secrets.
func genKeyFile(a appdata.AppData, env string, c keyCategory) (string, error) {
	if fileExists(configpaths.EnvKeyFile(a.UmbrellaDir, env, c.category)) {
		return "", nil
	}
	return fsgen.Generate(configpaths.EnvKeysDir(a.UmbrellaDir, env), c.category+".exs", keysFile(a.AppNameSnake, env, c), "gen_keys")
}

// genCategoryKeys ports gen_category_keys: writes one category's key file in every env.
func genCategoryKeys(a appdata.AppData, c keyCategory) error {
	for _, env := range configpaths.ConfigEnvs {
		if _, err := genKeyFile(a, env, c); err != nil {
			return err
		}
	}
	return nil
}

// envConfigImport ports ENV_CONFIG_IMPORT: the env config import, with the comments above it.
var envConfigImport = regexp.MustCompile(`\n((?:#[^\n]*\n)*import_config "#\{config_env\(\)\}/config\.exs")`)

// withRepoTypes ports withRepoTypes: the repo's Postgrex types, set before the env config import.
func withRepoTypes(d db.Names) func(string) string {
	return func(content string) string {
		line := "config :" + d.OtpApp + ", " + d.Repo + ", types: " + postgrexTypesModule(d.Repo)
		if strings.Contains(content, line) {
			return content
		}
		return replaceFirst(envConfigImport, content, func(m []string) string { return "\n" + line + "\n\n" + m[1] })
	}
}

const embeddedRuntimeMarker = "# ** EMBEDDED **"

func runtimeToken(camel string) string {
	return render("embedded_runtime_token", tmpl.Vars{"RUNTIME_MARKER": embeddedRuntimeMarker, "camel": camel})
}

// appendIfExists ports appendIfExists.
func appendIfExists(file, marker, text string) (string, error) {
	if !fileExists(file) {
		return "", nil
	}
	return fsgen.AppendOnce(file, marker, text, embeddedCaller)
}

// InjectEmbedded ports inject_embedded.
func InjectEmbedded(g genfile.Generator) error {
	d, a := g.Target.Db, g.App
	config := filepath.Join(a.UmbrellaDir, "config")
	steps := []func() (string, error){
		func() (string, error) {
			return injshared.RewriteIfExists(filepath.Join(d.DbDir, "mix.exs"), injshared.WithMixDep(components.ImmLibDep("imm_embed")), embeddedCaller)
		},
		func() (string, error) {
			return injshared.RewriteIfExists(filepath.Join(config, "config.exs"), withRepoTypes(d), embeddedCaller)
		},
		func() (string, error) {
			return appendIfExists(filepath.Join(config, "runtime.exs"), embeddedRuntimeMarker, runtimeToken(a.AppNameCamel))
		},
		func() (string, error) { return "", genCategoryKeys(a, embeddingKeys) },
	}
	for _, s := range steps {
		if _, err := s(); err != nil {
			return err
		}
	}
	return nil
}
