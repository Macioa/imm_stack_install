package release

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/terraform/tf_common.ts.

var Clouds = []string{"gcp", "aws", "azure"}

func commonVariables() string { return render("tf_common_variables", nil) }
func ingressVariable() string { return render("tf_ingress_variable", nil) }
func cloudName(parts ...string) string {
	return strings.ReplaceAll(strings.Join(parts, "-"), "_", "-")
}

// tfAppEnv: a component's settings as [name, HCL expression]
func tfAppEnv(a appdata.AppData, cs []Component, c Component, dbHost func(Component) string) []pair {
	out := []pair{{"DATABASE_USER", `"postgres"`}, {"DATABASE_PASSWORD", "var.db_password"}}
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

// maxReleaseName: IAM roles take 64 characters, suffixes included
const maxReleaseName = 45

var trailingDashes = regexp.MustCompile(`-+$`)

// releaseResource: the name of what a whole release shares (cluster, roles, network). It holds the
// components, so two releases of one env never claim the same name; past maxReleaseName it ends in a hash.
func releaseResource(a appdata.AppData, r Release) string {
	parts := []string{r.Env, a.AppNameSnake}
	for _, c := range r.Components {
		parts = append(parts, c.Name)
	}
	full := cloudName(parts...)
	if len(full) <= maxReleaseName {
		return full
	}
	sum := sha256.Sum256([]byte(full))
	return trailingDashes.ReplaceAllString(full[:maxReleaseName-7], "") + "-" + hex.EncodeToString(sum[:])[:6]
}

func secretVariables() string   { return render("tf_secret_variables", nil) }
func infisicalProvider() string { return render("tf_infisical_provider", nil) }

// infisical: looks secrets up only when a project id is set. The provider logs in with
// INFISICAL_UNIVERSAL_AUTH_CLIENT_ID / _CLIENT_SECRET from the env, so nothing secret is on disk.
func infisical(env string) string { return render("tf_infisical", tmpl.Vars{"env": env}) }

// dbPassword: TF_VAR_db_password, then Infisical's <PREFIX>_DATABASE_PASSWORD, then a generated one
func dbPassword(a appdata.AppData, db Component) pair {
	return pair{db.App, `coalesce(var.db_password, try(local.secrets["` + DbEnvPrefix(a, db) + `_DATABASE_PASSWORD"].value, null), random_password.` + db.App + `.result)`}
}

func dbPasswords(a appdata.AppData, cs []Component) string {
	pairs, randoms := []pair{}, ""
	for _, db := range Databases(cs) {
		pairs = append(pairs, dbPassword(a, db))
		randoms += "\n\n" + render("tf_random_password", tmpl.Vars{"db.app": db.App})
	}
	return render("tf_db_passwords", tmpl.Vars{"passwords": attributes(pairs, 4), "randomPasswords": randoms})
}

// hasEndpoint: a UI, or an Elixir app with a router (AppData.WebApiDirs)
func hasEndpoint(a appdata.AppData, c Component) bool {
	if c.Kind == "ui" {
		return true
	}
	for _, dir := range a.WebApiDirs {
		if strings.HasSuffix(strings.ReplaceAll(dir, "\\", "/"), "/"+c.App) {
			return true
		}
	}
	return false
}

// dbEnv: the env vars ImmReleaseManager.Db reads for one database
func dbEnv(a appdata.AppData, db Component, dbHost func(Component) string) []pair {
	prefix := DbEnvPrefix(a, db)
	return []pair{
		{prefix + "_DATABASE_HOST", dbHost(db)},
		{prefix + "_DATABASE_NAME", `"` + db.App + `"`},
		{prefix + "_DATABASE_PASSWORD", `local.db_passwords["` + db.App + `"]`},
		{prefix + "_DATABASE_SSL", `"true"`},
	}
}

// releaseEnv: PORT only for components that serve HTTP
func releaseEnv(a appdata.AppData, cs []Component, c Component, dbHost func(Component) string) []pair {
	out := []pair{{"DATABASE_USER", `"postgres"`}}
	if hasEndpoint(a, c) {
		for _, e := range PortEnvs(c) {
			out = append(out, pair{e, `"` + port + `"`})
		}
	}
	for _, db := range Databases(cs) {
		out = append(out, dbEnv(a, db, dbHost)...)
	}
	return out
}

// queueVariables: defaults the developer changes here or in the release's .auto.tfvars
func queueVariables(queues []ReleaseQueue) string {
	if len(queues) == 0 {
		return ""
	}
	out := []string{render("tf_batch_size_variable", nil)}
	for _, q := range queues {
		for _, w := range q.Workers {
			out = append(out, render("tf_max_concurrency_variable", tmpl.Vars{"name": w.Name, "maxConcurrency": strconv.Itoa(q.MaxConcurrency)}))
		}
	}
	return strings.Join(out, "\n\n")
}

// queueVariablesBlock: `${queues.length ? `\n${queueVariables(queues)}\n` : ""}`
func queueVariablesBlock(queues []ReleaseQueue) string {
	if len(queues) == 0 {
		return ""
	}
	return "\n" + queueVariables(queues) + "\n"
}

// joinNonEmpty: [...].filter(Boolean).join(sep)
func joinNonEmpty(parts []string, sep string) string {
	out := []string{}
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}
