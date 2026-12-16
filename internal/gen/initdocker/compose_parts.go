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

func sharedBuild(file, target, args string) string {
	return "build:\n  context: ..\n  dockerfile: docker/shared/" + file + "\n  target: " + target + args
}

// Every Elixir build compiles the secrets in: docker/.env goes in as the build_env build secret
const mixEnvArg = "\n  args:\n    MIX_ENV: ${MIX_ENV:-docker}\n  secrets:\n    - build_env"

// buildSecrets: top level of each compose file, the build secret the Elixir builds mount
const buildSecrets = "secrets:\n  build_env:\n    file: .env"

var appEnv = []pair{
	{"PHX_HOST", "${PHX_HOST:-localhost}"},
	{"DATABASE_USER", "postgres"},
	{"DATABASE_PASSWORD", "postgres"},
}

func portEnv(c Component) []pair {
	out := []pair{}
	for _, e := range PortEnvs(c) {
		out = append(out, pair{e, strconv.Itoa(ContainerPort)})
	}
	return out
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
