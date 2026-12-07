package release

import (
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/terraform/tf_common.ts, tf_gcp.ts, tf_aws.ts and tf_azure.ts.

var Clouds = []string{"gcp", "aws", "azure"}

func commonVariables() string { return render("tf_common_variables", nil) }
func ingressVariable() string { return render("tf_ingress_variable", nil) }
func cloudName(parts ...string) string {
	return strings.ReplaceAll(strings.Join(parts, "-"), "_", "-")
}

// tfAppEnv: a component's settings as [name, HCL expression]
func tfAppEnv(a appdata.AppData, cs []Component, c Component, dbHost func(Component) string) []pair {
	out := []pair{{"SECRET_KEY_BASE", "var.secret_key_base"}, {"DATABASE_USER", `"postgres"`}, {"DATABASE_PASSWORD", "var.db_password"}}
	for _, e := range PortEnvs(c) {
		out = append(out, pair{e, `"` + port + `"`})
	}
	for _, d := range Databases(cs) {
		out = append(out, pair{DbEnvPrefix(a, d) + "_DATABASE_HOST", dbHost(d)})
	}
	return out
}

var noTimeSeries = []string{"gcp", "aws"}

// TimeSeriesUnsupported: Cloud SQL and RDS have no TimescaleDB
func TimeSeriesUnsupported(cloud string, cs []Component) []Component {
	if cloud == "" || !has(noTimeSeries, cloud) {
		return []Component{}
	}
	return filter(Databases(cs), func(d Component) bool { return has(d.Aspects, "time_series") })
}

func TimeSeriesWarning(cloud string, db Component) string {
	return db.App + " uses time series, but " + strings.ToUpper(cloud) + "'s managed Postgres has no TimescaleDB: its migration will fail. " +
		"Point " + db.App + " at a server with TimescaleDB (Timescale Cloud, or the pg_time_series image on a VM)."
}

func timeSeriesComment(cloud string, db Component) string {
	if has(db.Aspects, "time_series") {
		return "# WARNING: " + TimeSeriesWarning(cloud, db) + "\n"
	}
	return ""
}

func tfHeader(cloud, release string) string {
	return render("tf_header", tmpl.Vars{"release": release, "cloud.toUpperCase()": strings.ToUpper(cloud)})
}

func envBlocks(pairs []pair) string {
	out := []string{}
	for _, p := range pairs {
		out = append(out, "      env {\n        name  = \""+p[0]+"\"\n        value = "+p[1]+"\n      }")
	}
	return strings.Join(out, "\n")
}

func containerEnv(pairs []pair) string {
	out := []string{}
	for _, p := range pairs {
		out = append(out, `        { name = "`+p[0]+`", value = `+p[1]+` }`)
	}
	return strings.Join(out, ",\n")
}

func dbVars(cloud, env string, db Component) tmpl.Vars {
	return tmpl.Vars{"db.app": db.App, "envDb": cloudName(env, db.App), "timeSeriesComment": timeSeriesComment(cloud, db)}
}

func componentTfVars(a appdata.AppData, r Release, c Component, dbHost func(Component) string, envFn func([]pair) string) tmpl.Vars {
	return tmpl.Vars{
		"component.name":  c.Name,
		"envAppComponent": cloudName(r.Env, a.AppNameSnake, c.Name),
		"envComponent":    cloudName(r.Env, c.Name),
		"componentCloud":  cloudName(c.Name),
		"CONTAINER_PORT":  port,
		"env":             envFn(tfAppEnv(a, r.Components, c, dbHost)),
	}
}

func topVars(a appdata.AppData, r Release, cloud, name string, resources []string) tmpl.Vars {
	return tmpl.Vars{
		"header":           tfHeader(cloud, name),
		"COMMON_VARIABLES": commonVariables(),
		"INGRESS_VARIABLE": ingressVariable(),
		"envApp":           cloudName(r.Env, a.AppNameSnake),
		"CONTAINER_PORT":   port,
		"resources":        strings.Join(resources, "\n\n"),
	}
}

// --- gcp ---

func tfGcp(a appdata.AppData, r Release, name string) string {
	dbHost := func(d Component) string { return "google_sql_database_instance." + d.App + ".private_ip_address" }
	res := []string{}
	if len(Databases(r.Components)) > 0 {
		res = append(res, render("tf_gcp_4", tmpl.Vars{"envAppSql": cloudName(r.Env, a.AppNameSnake, "sql")}))
	}
	for _, d := range Databases(r.Components) {
		res = append(res, render("tf_gcp_1", dbVars("gcp", r.Env, d)))
	}
	for _, c := range Runnable(r.Components) {
		res = append(res, render("tf_gcp_3", componentTfVars(a, r, c, dbHost, envBlocks)))
	}
	return render("tf_gcp_5", topVars(a, r, "gcp", name, res))
}

// --- aws ---

func tfAws(a appdata.AppData, r Release, name string) string {
	dbHost := func(d Component) string { return "aws_db_instance." + d.App + ".address" }
	res := []string{}
	for _, d := range Databases(r.Components) {
		res = append(res, render("tf_aws_1", dbVars("aws", r.Env, d)))
	}
	for _, c := range Runnable(r.Components) {
		res = append(res, render("tf_aws_3", componentTfVars(a, r, c, dbHost, containerEnv)))
	}
	return render("tf_aws_4", topVars(a, r, "aws", name, res))
}

// --- azure ---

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

var providers = map[string]func(appdata.AppData, Release, string) string{"gcp": tfGcp, "aws": tfAws, "azure": tfAzure}
