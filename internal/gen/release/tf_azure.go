package release

import (
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/terraform/tf_azure.ts.

// Flexible Server allows pgvector (VECTOR) and TimescaleDB once they are on its extension list
var azureExtensions = map[string]string{"vector": "VECTOR", "time_series": "TIMESCALEDB"}

func azureExtensionsFor(db Component) string {
	if len(db.Aspects) == 0 {
		return ""
	}
	exts := []string{}
	for _, a := range db.Aspects {
		exts = append(exts, azureExtensions[a])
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

func tfAzure(a appdata.AppData, r Release, name string) string {
	dbHost := func(d Component) string { return "azurerm_postgresql_flexible_server." + d.App + ".fqdn" }
	res := []string{}
	for _, d := range Databases(r.Components) {
		res = append(res, render("tf_azure_2", tmpl.Merge(dbVars("azure", r.Env, d), tmpl.Vars{"extensions": azureExtensionsFor(d)})))
	}
	for _, c := range Runnable(r.Components) {
		res = append(res, render("tf_azure_4", componentTfVars(a, r, c, dbHost, envBlocks)))
	}
	v := topVars(a, r, "azure", name, res)
	v["registryName"] = notAlnum.ReplaceAllString(r.Env+a.AppNameSnake, "")
	return render("tf_azure_5", v)
}
