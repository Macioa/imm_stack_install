package release

import (
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/terraform/tf_azure.ts.

// Flexible Server allows pgvector (VECTOR) and TimescaleDB once they are on its extension list
var allowedExtensionNames = map[string]string{"vector": "VECTOR", "time_series": "TIMESCALEDB"}

func azureExtensionsFor(db Component) string {
	if len(db.Aspects) == 0 {
		return ""
	}
	exts := []string{}
	for _, a := range db.Aspects {
		exts = append(exts, allowedExtensionNames[a])
	}
	out := "\n\nresource \"azurerm_postgresql_flexible_server_configuration\" \"" + db.App + "_extensions\" {\n" +
		"  name      = \"azure.extensions\"\n" +
		"  server_id = azurerm_postgresql_flexible_server." + db.App + ".id\n" +
		"  value     = \"" + strings.Join(exts, ",") + "\"\n}"
	if has(db.Aspects, "time_series") {
		out += "\n\nresource \"azurerm_postgresql_flexible_server_configuration\" \"" + db.App + "_preload\" {\n" +
			"  name      = \"shared_preload_libraries\"\n" +
			"  server_id = azurerm_postgresql_flexible_server." + db.App + ".id\n" +
			"  value     = \"timescaledb\"\n}"
	}
	return out
}

var notAlnum = regexp.MustCompile(`[^a-z0-9]`)

func azureDbHost(d Component) string {
	return "azurerm_postgresql_flexible_server." + d.App + ".fqdn"
}

// dbSettingsOutput: this file has no Infisical provider, so in prod these are copied into the
// project by hand
func dbSettingsOutput(a appdata.AppData, r Release) string {
	settings := []pair{}
	for _, s := range allDbSettings(a, r.Components, azureDbHost) {
		if !strings.HasSuffix(s[0], "_PASSWORD") {
			settings = append(settings, s)
		}
	}
	if !isProd(r.Env) || len(settings) == 0 {
		return ""
	}
	return render("tf_azure_settings_output", tmpl.Vars{"env": r.Env, "settings": attributes(settings, 4)})
}

func tfAzure(a appdata.AppData, r Release, name string) string {
	dbHost := azureDbHost
	res := []string{}
	for _, d := range Databases(r.Components) {
		res = append(res, render("tf_azure_2", tmpl.Merge(dbVars("azure", r.Env, d), tmpl.Vars{"extensions": azureExtensionsFor(d)})))
	}
	for _, c := range Runnable(r.Components) {
		res = append(res, render("tf_azure_4", componentTfVars(a, r, c, dbHost, envBlocks)))
	}
	res = append(res, dbSettingsOutput(a, r))
	v := topVars(a, r, "azure", name, res)
	v["resources"] = joinNonEmpty(res, "\n\n")
	v["infisicalVariables"] = infisicalVariables(r.Env)
	v["dbPasswords"] = strings.Join(mapComponents(Databases(r.Components), func(d Component) string { return `"` + d.App + `" = var.db_password` }), ", ")
	v["registryName"] = notAlnum.ReplaceAllString(r.Env+a.AppNameSnake, "")
	return render("tf_azure_5", v)
}
