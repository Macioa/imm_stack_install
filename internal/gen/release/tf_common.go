package release

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/terraform/tf_common.ts.

var Clouds = []string{"gcp", "aws", "azure"}

// ingressVariable: everyone in a -public release; otherwise there is no default, so Terraform asks
func ingressVariable(r Release) string {
	everyone := ""
	if r.IsPublic {
		everyone = "\n  default     = [\"0.0.0.0/0\"]"
	}
	return render("tf_ingress_variable", tmpl.Vars{"default": everyone})
}

func cloudName(parts ...string) string {
	return strings.ReplaceAll(strings.Join(parts, "-"), "_", "-")
}

var cloudsWithoutTimescale = []string{"gcp", "aws"}

// TimeSeriesUnsupported: Cloud SQL and RDS have no TimescaleDB
func TimeSeriesUnsupported(cloud string, cs []Component) []Component {
	if cloud == "" || !has(cloudsWithoutTimescale, cloud) {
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
	return names.ShortName(cloudName(parts...), maxReleaseName)
}

func secretVariables() string   { return render("tf_secret_variables", nil) }
func infisicalProvider() string { return render("tf_infisical_provider", nil) }

func isProd(env string) bool { return env == "prod" }

// infisicalVariables: the login the containers read their settings with, a machine identity: in
// prod it is all they get. Its secret comes from TF_VAR_infisical_client_secret, never from a file.
func infisicalVariables(env string) string {
	v := tmpl.Vars{
		"env":           env,
		"comment":       "# Empty: no Infisical, for Terraform or for the containers",
		"type":          "type    = string\n  default = \"\"",
		"secretDefault": "\n  default   = \"\"",
	}
	if isProd(env) {
		v["comment"], v["type"], v["secretDefault"] = "# The containers read every setting from this project", "type = string", ""
	}
	return render("tf_infisical_variables", v)
}

// infisical: looks secrets up only when a project id is set. The provider logs in with
// INFISICAL_UNIVERSAL_AUTH_CLIENT_ID / _CLIENT_SECRET from the env, so nothing secret is on disk.
func infisical(env string) string {
	return render("tf_infisical", tmpl.Vars{"infisicalVariables": infisicalVariables(env)})
}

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

// endpointsOf: the release's components that can be called
func endpointsOf(a appdata.AppData, r Release) []Component {
	return filter(Runnable(r.Components), func(c Component) bool { return hasEndpoint(a, c) })
}

// dbAccess: how a cloud's database is reached. host is an HCL expression; tls holds the certificate
// settings its server needs, named without the database's prefix.
type dbAccess struct {
	host func(Component) string
	tls  func(Component) []pair
}

// dbSettings: the settings ImmReleaseManager.Db reads for one database
func dbSettings(a appdata.AppData, db Component, access dbAccess) []pair {
	prefix := DbEnvPrefix(a, db)
	out := []pair{
		{prefix + "_DATABASE_HOST", access.host(db)},
		{prefix + "_DATABASE_NAME", `"` + db.App + `"`},
		{prefix + "_DATABASE_USER", `"postgres"`},
		{prefix + "_DATABASE_PASSWORD", `local.db_passwords["` + db.App + `"]`},
		{prefix + "_DATABASE_SSL", `"true"`},
	}
	for _, s := range access.tls(db) {
		out = append(out, pair{prefix + "_DATABASE_" + s[0], s[1]})
	}
	return out
}

// allDbSettings: databases(components).flatMap(dbSettings(appData, access))
func allDbSettings(a appdata.AppData, cs []Component, access dbAccess) []pair {
	out := []pair{}
	for _, db := range Databases(cs) {
		out = append(out, dbSettings(a, db, access)...)
	}
	return out
}

// hasSecretKey: an Elixir app with a router, which signs its cookies and tokens
func hasSecretKey(a appdata.AppData, c Component) bool { return c.Kind != "ui" && hasEndpoint(a, c) }

// secretKeySetting: Infisical's SECRET_KEY_BASE, else a generated one; in prod only Infisical's
func secretKeySetting(a appdata.AppData, r Release, c Component) []pair {
	if isProd(r.Env) || !hasSecretKey(a, c) {
		return nil
	}
	return []pair{{"SECRET_KEY_BASE", `try(local.secrets["SECRET_KEY_BASE"].value, random_password.secret_key_base.result)`}}
}

func secretKey(a appdata.AppData, r Release) string {
	signs := filter(r.Components, func(c Component) bool { return hasSecretKey(a, c) })
	if isProd(r.Env) || len(signs) == 0 {
		return ""
	}
	return render("tf_secret_key", nil)
}

// bootstrapEnv: what <App>.Settings needs to choose its rules and log in to Infisical
func bootstrapEnv(env string) []pair {
	return []pair{
		{"APP_ENV", `"` + env + `"`},
		{"INFISICAL_PROJECT_ID", "var.infisical_project_id"},
		{"INFISICAL_ENV", "var.infisical_env"},
		{"INFISICAL_SITE_URL", "var.infisical_host"},
		{"INFISICAL_CLIENT_ID", "var.infisical_client_id"},
		{"INFISICAL_CLIENT_SECRET", "var.infisical_client_secret"},
	}
}

// joinPairs: a new list holding every list's pairs
func joinPairs(lists ...[]pair) []pair {
	out := []pair{}
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

// releaseEnv: a UI's Node server gets its port; an app the Infisical login and, but in prod, the
// settings Terraform knows: its databases, its queues and a secret key
func releaseEnv(a appdata.AppData, r Release, c Component, settings []pair) []pair {
	switch {
	case c.Kind == "ui":
		return []pair{{"PORT", `"` + port + `"`}}
	case isProd(r.Env):
		return bootstrapEnv(r.Env)
	default:
		return joinPairs(bootstrapEnv(r.Env), secretKeySetting(a, r, c), settings)
	}
}

// savesSettings: prod containers ignore env vars, so Terraform puts what it knows in Infisical
func savesSettings(r Release, settings []pair) bool { return isProd(r.Env) && len(settings) > 0 }

// savedSettings: in a folder of the release's own. A secret of the same name in the project's root
// wins over these.
func savedSettings(a appdata.AppData, r Release, settings []pair) string {
	if !savesSettings(r, settings) {
		return ""
	}
	quoted := make([]string, len(settings))
	for i, s := range settings {
		quoted[i] = `"` + s[0] + `"`
	}
	return render("tf_saved_settings", tmpl.Vars{
		"releaseResource": releaseResource(a, r),
		"settings":        attributes(settings, 4),
		"names":           strings.Join(quoted, ", "),
	})
}

// savedSettingsFirst: a container starts once the settings it reads are in Infisical
func savedSettingsFirst(r Release, settings []pair) []string {
	if savesSettings(r, settings) {
		return []string{"infisical_secret.release"}
	}
	return []string{}
}

// dependsOn: a depends_on line at an indent, or nothing to wait for
func dependsOn(resources []string, indent int) string {
	if len(resources) == 0 {
		return ""
	}
	return "\n" + strings.Repeat(" ", indent) + "depends_on = [" + strings.Join(resources, ", ") + "]"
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
