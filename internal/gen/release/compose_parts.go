package release

import (
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

// Ports generators/init_docker/compose_parts.ts.

const mailpitUIPort, mailpitSMTPPort = "8025", "1025"

func composeHeader(what string) string {
	return "# " + what + `
# Rewritten from config :imm_release_manager, components: each time immutable adds a component.
# Change the images in docker/components and docker/shared; this file is regenerated.
# Mailpit runs only with the dev profile (COMPOSE_PROFILES in .env); production leaves it out.
`
}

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

type pair [2]string

func yamlEnv(pairs []pair) string {
	out := []string{}
	for _, p := range pairs {
		out = append(out, p[0]+`: "`+p[1]+`"`)
	}
	return strings.Join(out, "\n")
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
		out = append(out, pair{e, port})
	}
	return out
}

var postgresEnv = []pair{{"POSTGRES_USER", "postgres"}, {"POSTGRES_PASSWORD", "postgres"}}

func mailpitService(a appdata.AppData) string {
	return a.AppNameSnake + "_mailpit:\n  " + strings.Join(strings.Split(sharedBuild("mailpit.dockerfile", "mailpit", ""), "\n"), "\n  ") +
		"\n  profiles: [dev]\n  restart: unless-stopped\n  ports:\n    - \"" + mailpitUIPort + ":" + mailpitUIPort + "\"\n    - \"" + mailpitSMTPPort + ":" + mailpitSMTPPort + "\""
}

func healthy(services []string) string {
	if len(services) == 0 {
		return ""
	}
	parts := []string{}
	for _, s := range services {
		parts = append(parts, "  "+s+":\n    condition: service_healthy")
	}
	return "depends_on:\n" + strings.Join(parts, "\n")
}

func concat(lists ...[]pair) []pair {
	out := []pair{}
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

func itoa(n int) string { return strconv.Itoa(n) }
