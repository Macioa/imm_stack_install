// Package initdocker ports sync_docker from composite/init_docker and the generators it runs:
// generators/init_docker/{docker_names,compose_parts,gen_docker_component,gen_dockercompose,
// gen_dockercompose_cluster,gen_dockercompose_isolated}.ts. Every command that declares a
// component runs SyncDocker after it.
package initdocker

import (
	"embed"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

//go:embed templates/*.tmpl
var templates embed.FS

func render(name string, vars tmpl.Vars) string {
	raw, err := templates.ReadFile("templates/" + name + ".tmpl")
	if err != nil {
		panic(err)
	}
	return tmpl.Must(string(raw), vars)
}

type Component = components.Component

// ContainerPort: every container listens on 4000; compose maps each to its own host port.
const (
	ContainerPort = 4000
	Syntax        = "# syntax=docker/dockerfile:1"
)

// BuildEnvRun: a RUN that compiles: the build_env secret is loaded for it only
func BuildEnvRun(command string) string {
	return "RUN --mount=type=secret,id=build_env \\\n    set -a; [ -f /run/secrets/build_env ] && . /run/secrets/build_env; set +a; \\\n    " + command
}

var dbAspects = []string{"time_series", "vector"}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// PgStage: the shared Postgres stage a set of aspects needs: pg, pg_vector, pg_time_series_vector.
func PgStage(aspects []string) string {
	parts := []string{"pg"}
	for _, a := range dbAspects {
		if has(aspects, a) {
			parts = append(parts, a)
		}
	}
	return strings.Join(parts, "_")
}

// BaseStages: the shared stages a component builds FROM.
func BaseStages(c Component) []string {
	switch c.Kind {
	case "db":
		return []string{PgStage(c.Aspects)}
	case "ui":
		return []string{"elixir_build", "node_runtime"}
	case "mobile":
		return []string{"mobile_deps"}
	default:
		return []string{"elixir_build", "elixir_runtime"}
	}
}

func ComponentFile(c Component) string { return c.App + ".dockerfile" }

var dbSuffix = regexp.MustCompile(`_db$`)
var trailingNum = regexp.MustCompile(`\d+$`)

// DbEnvPrefix: AUTH for auth_db, MY_APP for the main db.
func DbEnvPrefix(a appdata.AppData, c Component) string {
	if c.Name == "db" {
		return a.AppNameCaps
	}
	return strings.ToUpper(dbSuffix.ReplaceAllString(c.Name, ""))
}

// PortEnvs: web reads PORT; an API reads <NAME>_PORT (or PORT<n> for a numbered one).
func PortEnvs(c Component) []string {
	out := []string{"PORT", strings.ToUpper(c.Name) + "_PORT"}
	if n := trailingNum.FindString(c.Name); n != "" {
		out = append(out, "PORT"+n)
	}
	return out
}

func filter(cs []Component, keep func(Component) bool) []Component {
	out := []Component{}
	for _, c := range cs {
		if keep(c) {
			out = append(out, c)
		}
	}
	return out
}

func Runnable(cs []Component) []Component {
	return filter(cs, func(c Component) bool { return c.Kind != "db" && c.Kind != "mobile" })
}

func Servable(cs []Component) []Component {
	return filter(cs, func(c Component) bool { return c.Kind != "mobile" })
}

func Databases(cs []Component) []Component {
	return filter(cs, func(c Component) bool { return c.Kind == "db" })
}
