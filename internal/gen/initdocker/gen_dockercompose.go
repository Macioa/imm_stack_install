package initdocker

import (
	"strconv"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/init_docker/gen_dockercompose.ts. One server holds every endpoint, so each
// Elixir component gets its own port in the one container. One Postgres holds every database, with
// every aspect any of them needs. The dev service runs mix against the mounted source and starts
// only through `run`.

type endpointPort struct {
	component Component
	port      int
}

// endpointPorts: one server holds every endpoint, each on its own port.
func endpointPorts(cs []Component) []endpointPort {
	out := []endpointPort{}
	for _, c := range cs {
		if c.Port != 0 {
			out = append(out, endpointPort{c, c.Port})
		}
	}
	return out
}

func serverEnv(db string) []pair { return concat(localEnv, []pair{{"DATABASE_HOST", db}}) }

func publishedPorts(cs []Component) string {
	mappings := []string{}
	for _, ep := range endpointPorts(cs) {
		p := strconv.Itoa(ep.port)
		mappings = append(mappings, p+":"+p)
	}
	return portMappings(mappings)
}

func serverService(app, db string, cs []Component) string {
	ports := publishedPorts(cs)
	if ports == "" {
		cp := strconv.Itoa(ContainerPort)
		ports = portMappings([]string{cp + ":" + cp})
	}
	return render("server_service", tmpl.Vars{
		"app":   app,
		"db":    db,
		"build": indent(2)(sharedBuild("elixir.dockerfile", "elixir_server", mixEnvArg)),
		"env":   indent(2)(settingsSources(serverEnv(db))),
		"ports": ports,
	})
}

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
		"app":      app,
		"db":       db,
		"build":    indent(2)(sharedBuild("elixir.dockerfile", "elixir_toolchain", "")),
		"envFiles": indent(2)(envFiles),
		"env":      indent(4)(yamlEnv(concat([]pair{{"MIX_ENV", "docker"}, {"NODE_ENV", "development"}, {"DATABASE_HOST", db}}, localEnv[1:]))),
	})
}

func singleCompose(a appdata.AppData, cs []Component) string {
	app := a.AppNameSnake
	db := app + "_db"
	return render("single_compose", tmpl.Vars{
		"header":   header("Single server: the whole umbrella in one container, one Postgres holding every database."),
		"services": services([]string{serverService(app, db, cs), dbService(db, cs), mailpitService(a), devService(app, db)}),
		"db":       db,
	})
}

func GenDockerCompose(a appdata.AppData, cs []Component) (string, error) {
	return fsgen.Generate(a.DockerDir, "compose.yaml", singleCompose(a, cs), "gen_docker_compose")
}
