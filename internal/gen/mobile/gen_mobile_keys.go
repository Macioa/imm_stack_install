package mobile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/names"
)

// keysHeader, groupBlock and keysFile port generators/init_configs/gen_keys.ts.
func keysHeader(appName, env, title string) string {
	return "import Config\n\n# " + title + " keys for the " + env + " environment.\n#\n" +
		"# Read by " + names.ToUpperCamel(appName) + ".Settings when the app starts, and named <GROUP>_<KEY> (email: [api_key: \"\"] is\n" +
		"# EMAIL_API_KEY). A value here wins over the env var of that name, which wins over Infisical; a blank\n" +
		"# one leaves it to them. With APP_ENV=prod this file is ignored: set the value in Infisical, or push\n" +
		"# it there with MIX_ENV=prod mix infisical.add_local_keys. Never commit real secrets.\n" +
		"# A feature whose keys are missing everywhere is switched off.\n"
}

type keyGroup struct {
	group   string
	comment []string
	keys    [][2]string
}

func groupBlock(g keyGroup) string {
	lines := []string{}
	for _, c := range g.comment {
		lines = append(lines, strings.TrimRight("    # "+c, " \t"))
	}
	keys := []string{}
	for _, kv := range g.keys {
		v, _ := json.Marshal(kv[1])
		keys = append(keys, "      "+kv[0]+": "+string(v))
	}
	lines = append(lines, "    "+g.group+": [", strings.Join(keys, ",\n"), "    ]")
	return strings.Join(lines, "\n")
}

func keysFile(appName, env, category, title string, groups []keyGroup) string {
	blocks := []string{}
	for _, g := range groups {
		blocks = append(blocks, groupBlock(g))
	}
	return keysHeader(appName, env, title) + "\nconfig :" + appName + ", :keys,\n  " + category + ": [\n" + strings.Join(blocks, ",\n\n") + "\n  ]\n"
}

// One group per mobile app, named after it, so two apps' keys never share an env var.
func mobileKeyGroups(n MobileNames) []keyGroup {
	return []keyGroup{{
		group: n.Name + "_android",
		comment: []string{
			"Android release signing. keystore_base64: the .jks/.keystore file, base64 encoded.",
			"Blank: the build is signed with the debug key (fine for testing, not for the stores).",
			"docker build reads them as secrets: infisical run --env=prod -- docker build ... (docker/components/" + n.App + ".dockerfile)",
		},
		keys: [][2]string{{"keystore_base64", ""}, {"keystore_password", ""}, {"key_alias", ""}, {"key_password", ""}},
	}}
}

// GenMobileKeys ports gen_mobile_keys: prod only, never overwriting an existing key file.
func GenMobileKeys(a appdata.AppData, n MobileNames) (string, error) {
	dir := filepath.Join(a.UmbrellaDir, "config", "prod", "external_service_keys")
	file := filepath.Join(dir, n.Name+".exs")
	if _, err := os.Stat(file); err == nil {
		return file, nil
	}
	return fsgen.Generate(dir, n.Name+".exs", keysFile(a.AppNameSnake, "prod", n.Name, n.App+" signing", mobileKeyGroups(n)), "gen_keys")
}
