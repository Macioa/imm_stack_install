package initdocker

import (
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/init_docker/gen_dockercompose.ts.

type endpointPort struct {
	component Component
	port      int
}

// endpointPorts: one server holds every endpoint, each Elixir component on its own port.
func endpointPorts(cs []Component) []endpointPort {
	out := []endpointPort{}
	for _, c := range cs {
		if c.Kind == "elixir" {
			out = append(out, endpointPort{c, ContainerPort + len(out)})
		}
	}
	return out
}

func serverEnv(db string, cs []Component) []pair {
	out := concat(appEnv, []pair{{"DATABASE_HOST", db}})
	for _, ep := range endpointPorts(cs) {
		for _, env := range PortEnvs(ep.component) {
			if env != "PORT" {
				out = append(out, pair{env, strconv.Itoa(ep.port)})
			}
		}
	}
	return out
}

func serverService(app, db string, cs []Component) string {
	lines := []string{}
	for _, ep := range endpointPorts(cs) {
		p := strconv.Itoa(ep.port)
		lines = append(lines, `    - "`+p+":"+p+`"`)
	}
	ports := strings.Join(lines, "\n")
	if ports == "" {
		cp := strconv.Itoa(ContainerPort)
		ports = `    - "` + cp + ":" + cp + `"`
	}
	return render("server_service", tmpl.Vars{
		"app":   app,
		"db":    db,
		"build": indent(2)(sharedBuild("elixir.dockerfile", "elixir_server", mixEnvArg)),
		"env":   indent(4)(yamlEnv(serverEnv(db, cs))),
		"ports": ports,
	})
}

// dbService: one Postgres for every database, with every aspect any of them needs.
func dbService(db string, cs []Component) string {
	aspects := []string{}
	for _, d := range Databases(cs) {
		aspects = append(aspects, d.Aspects...)
	}
	names := joinMap(Databases(cs), ",", func(c Component) string { return c.App })
	return render("db_service", tmpl.Vars{
		"db":    db,
		"build": indent(2)(sharedBuild("postgres.dockerfile", PgStage(aspects), "")),
		"env":   indent(4)(yamlEnv(concat(postgresEnv, []pair{{"POSTGRES_DATABASES", names}}))),
	})
}

func devService(app, db string) string {
	return render("dev_service", tmpl.Vars{
		"app":   app,
		"db":    db,
		"build": indent(2)(sharedBuild("elixir.dockerfile", "elixir_toolchain", "")),
		"env":   indent(4)(yamlEnv(concat([]pair{{"MIX_ENV", "docker"}, {"NODE_ENV", "development"}, {"DATABASE_HOST", db}}, appEnv[1:]))),
	})
}

func singleCompose(a appdata.AppData, cs []Component) string {
	app := a.AppNameSnake
	db := app + "_db"
	return render("single_compose", tmpl.Vars{
		"header":        header("Single server: the whole umbrella in one container, one Postgres holding every database."),
		"services":      services([]string{serverService(app, db, cs), dbService(db, cs), mailpitService(a), devService(app, db)}),
		"db":            db,
		"BUILD_SECRETS": buildSecrets,
	})
}

func GenDockerCompose(a appdata.AppData, cs []Component) (string, error) {
	return fsgen.Generate(a.DockerDir, "compose.yaml", singleCompose(a, cs), "gen_docker_compose")
}
