package initdocker

import (
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/init_docker/compose_parts.ts.

type pair [2]string

func header(what string) string { return render("compose_header", tmpl.Vars{"what": what}) }

func indent(spaces int) func(string) string {
	pad := strings.Repeat(" ", spaces)
	return func(text string) string {
		lines := strings.Split(text, "\n")
		for i, l := range lines {
			if l != "" {
				lines[i] = pad + l
			}
		}
		return strings.Join(lines, "\n")
	}
}

func yamlEnv(pairs []pair) string {
	lines := make([]string, len(pairs))
	for i, p := range pairs {
		lines[i] = p[0] + `: "` + p[1] + `"`
	}
	return strings.Join(lines, "\n")
}

func portMappings(mappings []string) string {
	lines := make([]string, len(mappings))
	for i, m := range mappings {
		lines[i] = `    - "` + m + `"`
	}
	return strings.Join(lines, "\n")
}

func sharedBuild(file, target, args string) string {
	return "build:\n  context: ..\n  dockerfile: docker/shared/" + file + "\n  target: " + target + args
}

const mixEnvArg = "\n  args:\n    MIX_ENV: ${MIX_ENV:-docker}"

// envFiles: .env is in git; .env.local is not, so the Infisical login goes there
const envFiles = "env_file:\n  - .env\n  - path: .env.local\n    required: false"

const configDir = "config/${MIX_ENV:-docker}"

// settingsSources: what <App>.Settings reads as an Elixir container starts: the env files, the env
// below, and the env's own config files, mounted because no image holds them. MIX_ENV=prod is
// APP_ENV=prod unless .env says otherwise, and then only the Infisical login counts.
func settingsSources(env []pair) string {
	return envFiles + "\nenvironment:\n  MIX_ENV: ${MIX_ENV:-docker}\n  APP_ENV: ${APP_ENV:-${MIX_ENV:-local}}\n" +
		indent(2)(yamlEnv(env)) + "\nvolumes:\n" +
		"  - ../" + configDir + "/external_service_keys:/app/" + configDir + "/external_service_keys:ro\n" +
		"  - ../" + configDir + "/connections:/app/" + configDir + "/connections:ro"
}

var localEnv = []pair{
	{"PHX_HOST", "${PHX_HOST:-localhost}"},
	{"DATABASE_USER", "postgres"},
	{"DATABASE_PASSWORD", "postgres"},
}

// portEnv: an Elixir endpoint listens on its own port; a Node server is told which
func portEnv(c Component) []pair {
	if c.Kind == "ui" {
		return []pair{{"PORT", strconv.Itoa(ContainerPort)}}
	}
	return []pair{}
}

var postgresEnv = []pair{{"POSTGRES_USER", "postgres"}, {"POSTGRES_PASSWORD", "postgres"}}

func mailpitService(a appdata.AppData) string {
	return render("mailpit", tmpl.Vars{
		"AppNameSnake":      a.AppNameSnake,
		"build":             strings.Join(strings.Split(sharedBuild("mailpit.dockerfile", "mailpit", ""), "\n"), "\n  "),
		"MAILPIT_UI_PORT":   "8025",
		"MAILPIT_SMTP_PORT": "1025",
	})
}

func healthy(services []string) string {
	if len(services) == 0 {
		return ""
	}
	lines := make([]string, len(services))
	for i, s := range services {
		lines[i] = "  " + s + ":\n    condition: service_healthy"
	}
	return "depends_on:\n" + strings.Join(lines, "\n")
}

func concat(lists ...[]pair) []pair {
	out := []pair{}
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

func joinMap(cs []Component, sep string, fn func(Component) string) string {
	parts := make([]string, len(cs))
	for i, c := range cs {
		parts[i] = fn(c)
	}
	return strings.Join(parts, sep)
}

func services(list []string) string {
	ind := indent(2)
	for i, s := range list {
		list[i] = ind(s)
	}
	return strings.Join(list, "\n\n")
}
