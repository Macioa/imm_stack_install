package release

import (
	"embed"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/names"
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

// IMAGES: every image is Alpine but the mobile one (JDK and Android SDK on Ubuntu)
var images = tmpl.Vars{
	"IMAGES.elixir":    "elixir:1.20-alpine",
	"IMAGES.alpine":    "alpine:3.22",
	"IMAGES.node":      "node:22-alpine",
	"IMAGES.postgres":  "postgres:17-alpine",
	"IMAGES.timescale": "timescale/timescaledb:latest-pg17",
	"IMAGES.pgvector":  "0.8.0",
	"IMAGES.android":   "reactnativecommunity/react-native-android:v22.0",
}

// ContainerPort: every container listens on 4000; compose maps each to its own host port
const ContainerPort = 4000

const Syntax = "# syntax=docker/dockerfile:1"

// BuildEnvRun: a RUN that compiles: the build_env secret is loaded for it only
func BuildEnvRun(command string) string {
	return "RUN --mount=type=secret,id=build_env \\\n    set -a; [ -f /run/secrets/build_env ] && . /run/secrets/build_env; set +a; \\\n    " + command
}

var port = strconv.Itoa(ContainerPort)

// DbAspects in utils/db_names order.
var DbAspects = []string{"time_series", "vector"}

func has(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// PgStage: the shared Postgres stage a set of aspects needs (pg, pg_vector, pg_time_series_vector)
func PgStage(aspects []string) string {
	parts := []string{"pg"}
	for _, a := range DbAspects {
		if has(aspects, a) {
			parts = append(parts, a)
		}
	}
	return strings.Join(parts, "_")
}

// BaseStages: the shared stages a component builds FROM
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

// DbEnvPrefix: AUTH for auth_db, MY_APP for the main db
func DbEnvPrefix(a appdata.AppData, c Component) string {
	if c.Name == "db" {
		return a.AppNameCaps
	}
	return names.ToCAPS(strings.TrimSuffix(c.Name, "_db"))
}

var trailingDigits = regexp.MustCompile(`\d+$`)

// PortEnvs: web reads PORT; an API reads <NAME>_PORT (or PORT<n> for a numbered one)
func PortEnvs(c Component) []string {
	out := []string{"PORT", names.ToCAPS(c.Name) + "_PORT"}
	if n := trailingDigits.FindString(c.Name); n != "" {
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
func Mobiles(cs []Component) []Component {
	return filter(cs, func(c Component) bool { return c.Kind == "mobile" })
}
func Databases(cs []Component) []Component {
	return filter(cs, func(c Component) bool { return c.Kind == "db" })
}

// generateOnce ports generateFileOnce: existing files are left as they are.
func generateOnce(dir, filename, content, caller string) ([]string, error) {
	if _, err := os.Stat(filepath.Join(dir, filename)); err == nil {
		return []string{}, nil
	}
	f, err := fsgen.Generate(dir, filename, content, caller)
	if err != nil {
		return nil, err
	}
	return []string{f}, nil
}

func generate(dir, filename, content, caller string) ([]string, error) {
	f, err := fsgen.Generate(dir, filename, content, caller)
	if err != nil {
		return nil, err
	}
	return []string{f}, nil
}
