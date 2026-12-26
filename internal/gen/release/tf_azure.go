package release

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/terraform/tf_azure.ts and tf_azure_app.ts.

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

// azureDb: Azure's certificates are publicly signed: the image's own list of authorities has them
var azureDb = dbAccess{
	func(d Component) string { return "azurerm_postgresql_flexible_server." + d.App + ".fqdn" },
	func(Component) []pair { return nil },
}

func azureDatabase(env string, d Component) string {
	return render("tf_azure_2", tmpl.Vars{"db.app": d.App, "envDb": cloudName(env, d.App), "extensions": azureExtensionsFor(d)})
}

// appOptions ports AppOptions: scaling holds lines of the template block, secrets more secret blocks,
// for Azure and not for the container, and ingress a way in; without one nothing can call the app.
type appOptions struct {
	settings                  []pair
	scaling, secrets, ingress string
}

func onNewLine(block string) string {
	if block == "" {
		return ""
	}
	return "\n" + block
}

// containerApp: one Azure container app, as web apps and queue workers share it
func containerApp(a appdata.AppData, r Release, c Component, o appOptions) string {
	return render("tf_azure_app", tmpl.Vars{
		"component.name": c.Name,
		"envComponent":   cloudName(r.Env, c.Name),
		"componentCloud": cloudName(c.Name),
		"secrets":        onNewLine(o.secrets),
		"scaling":        o.scaling,
		"env":            envBlocks(releaseEnv(a, r, c, o.settings)),
		"ingress":        onNewLine(o.ingress),
		"dependsOn":      dependsOn(savedSettingsFirst(r, o.settings), 2),
	})
}

func azureIngress(c Component) string {
	return render("tf_azure_ingress", tmpl.Vars{"containerPort": strconv.Itoa(containerPort(c))})
}

func tfAzure(a appdata.AppData, r Release, name string) string {
	queues := releaseQueues(a, r, "azure")
	settings := joinPairs(allDbSettings(a, r.Components, azureDb), queueSettings(a, r, queues, "azure"), connectionSetting(queues))
	resources := []string{secretKey(a, r)}
	for _, d := range Databases(r.Components) {
		resources = append(resources, azureDatabase(r.Env, d))
	}
	resources = append(resources, savedSettings(a, r, settings))
	for _, c := range serverComponents(r, queues) {
		resources = append(resources, containerApp(a, r, c, appOptions{settings: settings, scaling: "    min_replicas = 1", ingress: azureIngress(c)}))
	}
	resources = append(resources, azureQueues(a, r, queues, settings))
	return render("tf_azure_5", tmpl.Vars{
		"header":             tfHeader("azure", name),
		"INFISICAL_PROVIDER": infisicalProvider(),
		"ingressVariable":    ingressVariable(r),
		"SECRET_VARIABLES":   secretVariables(),
		"infisical":          infisical(r.Env),
		"dbPasswords":        dbPasswords(a, r.Components),
		"envApp":             cloudName(r.Env, a.AppNameSnake),
		"registryName":       notAlnum.ReplaceAllString(r.Env+a.AppNameSnake, ""),
		"resources":          joinNonEmpty(resources, "\n\n"),
	})
}
