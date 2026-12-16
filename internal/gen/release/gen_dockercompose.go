package release

import (
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

// Ports generators/init_docker/gen_dockercompose.ts, gen_dockercompose_cluster.ts and
// gen_dockercompose_isolated.ts.

type endpoint struct {
	c    Component
	port int
}

// One server holds every endpoint: each Elixir component gets its own port in the one container
func endpointPorts(cs []Component) []endpoint {
	out := []endpoint{}
	for _, c := range cs {
		if c.Kind == "elixir" {
			out = append(out, endpoint{c, ContainerPort + len(out)})
		}
	}
	return out
}

func serverEnv(db string, cs []Component) []pair {
	ports := []pair{}
	for _, e := range endpointPorts(cs) {
		for _, env := range PortEnvs(e.c) {
			if env != "PORT" {
				ports = append(ports, pair{env, itoa(e.port)})
			}
		}
	}
	return concat(appEnv, []pair{{"DATABASE_HOST", db}}, ports)
}

func serverService(app, db string, cs []Component) string {
	ports := []string{}
	for _, e := range endpointPorts(cs) {
		ports = append(ports, `    - "`+itoa(e.port)+":"+itoa(e.port)+`"`)
	}
	portLines := strings.Join(ports, "\n")
	if portLines == "" {
		portLines = `    - "` + port + ":" + port + `"`
	}
	return app + "_server:\n" + indent(2)(sharedBuild("elixir.dockerfile", "elixir_server", mixEnvArg)) +
		"\n  restart: unless-stopped\n  environment:\n" + indent(4)(yamlEnv(serverEnv(db, cs))) +
		"\n  ports:\n" + portLines + "\n  depends_on:\n    " + db + ":\n      condition: service_healthy"
}

// One Postgres for every database: the image with every aspect any of them needs
func dbService(db string, cs []Component) string {
	aspects, apps := []string{}, []string{}
	for _, d := range Databases(cs) {
		aspects = append(aspects, d.Aspects...)
		apps = append(apps, d.App)
	}
	return db + ":\n" + indent(2)(sharedBuild("postgres.dockerfile", PgStage(aspects), "")) +
		"\n  restart: unless-stopped\n  environment:\n" +
		indent(4)(yamlEnv(concat(postgresEnv, []pair{{"POSTGRES_DATABASES", strings.Join(apps, ",")}}))) +
		"\n  volumes:\n    - " + db + "_data:/var/lib/postgresql/data\n  ports:\n    - \"5432:5432\""
}

func devService(app, db string) string {
	return app + "_dev:\n" + indent(2)(sharedBuild("elixir.dockerfile", "elixir_toolchain", "")) +
		"\n  profiles: [tools]\n  working_dir: /app\n  volumes:\n    - ../:/app:cached\n    - dev_build:/app/_build\n  environment:\n" +
		indent(4)(yamlEnv(concat([]pair{{"MIX_ENV", "docker"}, {"NODE_ENV", "development"}, {"DATABASE_HOST", db}}, appEnv[1:]))) +
		"\n  ports:\n    - \"5173-5183:5173-5183\"\n  depends_on:\n    - " + db + "\n  tty: true\n  stdin_open: true"
}

func services(list []string) string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = indent(2)(s)
	}
	return strings.Join(out, "\n\n")
}

func singleCompose(a appdata.AppData, cs []Component) string {
	app := a.AppNameSnake
	db := app + "_db"
	return composeHeader("Single server: the whole umbrella in one container, one Postgres holding every database.") +
		"\nservices:\n" + services([]string{serverService(app, db, cs), dbService(db, cs), mailpitService(a), devService(app, db)}) +
		"\n\nvolumes:\n  " + db + "_data:\n  dev_build:\n\n" + buildSecrets + "\n"
}

func GenDockerCompose(a appdata.AppData, cs []Component) ([]string, error) {
	return generate(a.DockerDir, "compose.yaml", singleCompose(a, cs), "gen_docker_compose")
}

// --- cluster ---

var nodes = []int{1, 2, 3}

const defaultCookie = "immutable_dev_cookie"

func nodeName(n int) string { return "node" + itoa(n) }

func clusterHosts() string {
	out := []string{}
	for _, n := range nodes {
		out = append(out, "app@"+nodeName(n))
	}
	return strings.Join(out, ",")
}

// nodeUrls: where the browser reaches this node's other endpoints (<NAME>_URL): its Swagger signs in on
// its own auth, not node 1's
func nodeUrls(cs []Component, node int) []pair {
	out := []pair{}
	for _, ep := range endpointPorts(cs) {
		if ep.c.Name != "web" {
			out = append(out, pair{strings.ToUpper(ep.c.Name) + "_URL", "http://localhost:" + itoa(ep.port+(node-1)*100)})
		}
	}
	return out
}

func nodeService(app, db string, cs []Component, node int) string {
	ports := []string{}
	for _, e := range endpointPorts(cs) {
		ports = append(ports, `    - "`+itoa(e.port+(node-1)*100)+":"+itoa(e.port)+`"`)
	}
	return app + "_" + nodeName(node) + ":\n  image: " + app + "/server\n  pull_policy: never\n  hostname: " + nodeName(node) +
		"\n  restart: unless-stopped\n  command: elixir --sname app --cookie ${CLUSTER_COOKIE:-" + defaultCookie +
		"} -S mix phx.server --no-compile --no-deps-check\n  environment:\n" +
		indent(4)(yamlEnv(concat(serverEnv(db, cs), []pair{{"CLUSTER_HOSTS", clusterHosts()}}, nodeUrls(cs, node)))) +
		"\n  ports:\n" + strings.Join(ports, "\n") + "\n  depends_on:\n    " + app + "_migrate:\n      condition: service_completed_successfully"
}

func clusterMigrateService(app, db string, cs []Component) string {
	return app + "_migrate:\n  image: " + app + "/server\n" + indent(2)(sharedBuild("elixir.dockerfile", "elixir_server", mixEnvArg)) +
		"\n  command: mix ecto.migrate --no-compile\n  environment:\n" + indent(4)(yamlEnv(serverEnv(db, cs))) +
		"\n  depends_on:\n    " + db + ":\n      condition: service_healthy"
}

func clusterCompose(a appdata.AppData, cs []Component) string {
	app := a.AppNameSnake
	db := app + "_db"
	list := []string{clusterMigrateService(app, db, cs)}
	for _, n := range nodes {
		list = append(list, nodeService(app, db, cs, n))
	}
	list = append(list, dbService(db, cs), mailpitService(a))
	return composeHeader("Cluster: the single server as "+itoa(len(nodes))+" clustered nodes, one Postgres holding every database.") +
		"\nservices:\n" + services(list) + "\n\nvolumes:\n  " + db + "_data:\n\n" + buildSecrets + "\n"
}

func GenDockerComposeCluster(a appdata.AppData, cs []Component) ([]string, error) {
	return generate(a.DockerDir, "compose.cluster.yaml", clusterCompose(a, cs), "gen_docker_compose_cluster")
}

// --- isolated ---

func stageFile(stage string) string {
	switch stage {
	case "elixir_build", "elixir_runtime":
		return "elixir.dockerfile"
	case "node_runtime":
		return "node.dockerfile"
	default:
		return "postgres.dockerfile"
	}
}

func sharedService(app, stage string) string {
	args := ""
	if stage == "elixir_build" {
		args = mixEnvArg
	}
	return app + "_" + stage + ":\n" + indent(2)(sharedBuild(stageFile(stage), stage, args)) + "\n  scale: 0"
}

func stageService(app, stage string) string {
	if stage == "elixir_build" {
		return app + "_migrate"
	}
	return app + "_" + stage
}

func contexts(app string, c Component) string {
	out := []string{}
	for _, s := range BaseStages(c) {
		out = append(out, s+": service:"+stageService(app, s))
	}
	return strings.Join(out, "\n")
}

func componentBuild(app string, c Component) string {
	return "build:\n  context: ..\n  dockerfile: docker/components/" + ComponentFile(c) + "\n  target: " + c.Name +
		"\n  additional_contexts:\n" + indent(4)(contexts(app, c)) + componentSecrets(c)
}

// componentSecrets: every build but a database's compiles the secrets in
func componentSecrets(c Component) string {
	if c.Kind == "db" {
		return ""
	}
	return "\n  secrets:\n    - build_env"
}

func dbHosts(a appdata.AppData, cs []Component) []pair {
	out := []pair{}
	for _, d := range Databases(cs) {
		out = append(out, pair{DbEnvPrefix(a, d) + "_DATABASE_HOST", d.App})
	}
	return out
}

func componentUrls(cs []Component, c Component) []pair {
	out := []pair{}
	if c.Name != "web" {
		return out
	}
	for i, r := range Runnable(cs) {
		if r.Name != "web" {
			out = append(out, pair{strings.ToUpper(r.Name) + "_URL", "http://localhost:" + itoa(ContainerPort+i)})
		}
	}
	return out
}

func appService(a appdata.AppData, cs []Component) func(Component, int) string {
	return func(c Component, i int) string {
		return c.App + ":\n" + indent(2)(componentBuild(a.AppNameSnake, c)) + "\n  restart: unless-stopped\n  environment:\n" +
			indent(4)(yamlEnv(concat(appEnv, dbHosts(a, cs), portEnv(c), componentUrls(cs, c)))) +
			"\n  ports:\n    - \"" + itoa(ContainerPort+i) + ":" + port + "\"\n" +
			indent(2)("depends_on:\n  "+a.AppNameSnake+"_migrate:\n    condition: service_completed_successfully")
	}
}

func isolatedDbService(a appdata.AppData) func(Component, int) string {
	return func(c Component, i int) string {
		return c.App + ":\n" + indent(2)(componentBuild(a.AppNameSnake, c)) + "\n  restart: unless-stopped\n  environment:\n" +
			indent(4)(yamlEnv(postgresEnv)) + "\n  volumes:\n    - " + c.App + "_data:/var/lib/postgresql/data\n  ports:\n    - \"" + itoa(5432+i) + ":5432\""
	}
}

func isolatedMigrateService(a appdata.AppData, cs []Component) string {
	apps := []string{}
	for _, d := range Databases(cs) {
		apps = append(apps, d.App)
	}
	return a.AppNameSnake + "_migrate:\n" + indent(2)(sharedBuild("elixir.dockerfile", "elixir_build", mixEnvArg)) +
		"\n  command: mix ecto.migrate --no-compile\n  environment:\n" + indent(4)(yamlEnv(concat(appEnv, dbHosts(a, cs)))) +
		"\n" + indent(2)(healthy(apps))
}

func isolatedCompose(a appdata.AppData, cs []Component) string {
	app := a.AppNameSnake
	stages, seen := []string{}, map[string]bool{}
	for _, c := range cs {
		for _, s := range BaseStages(c) {
			if !seen[s] {
				seen[s] = true
				if s != "elixir_build" {
					stages = append(stages, s)
				}
			}
		}
	}
	list := []string{isolatedMigrateService(a, cs)}
	for _, s := range stages {
		list = append(list, sharedService(app, s))
	}
	for i, c := range Runnable(cs) {
		list = append(list, appService(a, cs)(c, i))
	}
	for i, d := range Databases(cs) {
		list = append(list, isolatedDbService(a)(d, i))
	}
	list = append(list, mailpitService(a))
	vols := []string{}
	for _, d := range Databases(cs) {
		vols = append(vols, "  "+d.App+"_data:")
	}
	return composeHeader("Isolated: every component in its own container, every database on its own Postgres.") +
		"\nservices:\n" + services(list) + "\n\nvolumes:\n" + strings.Join(vols, "\n") + "\n\n" + buildSecrets + "\n"
}

func GenDockerComposeIsolated(a appdata.AppData, cs []Component) ([]string, error) {
	return generate(a.DockerDir, "compose.isolated.yaml", isolatedCompose(a, cs), "gen_docker_compose_isolated")
}

// SyncDocker ports composite/init_docker sync_docker: every component's dockerfile (new ones
// only) and all three compose files, from the components list.
func SyncDocker(a appdata.AppData) ([]string, error) {
	cs := GetComponents(a)
	svc := Servable(cs)
	out := []string{}
	for _, c := range cs {
		f, err := GenDockerComponent(a, c)
		if err != nil {
			return nil, err
		}
		out = append(out, f...)
	}
	for _, gen := range []func(appdata.AppData, []Component) ([]string, error){GenDockerCompose, GenDockerComposeCluster, GenDockerComposeIsolated} {
		f, err := gen(a, svc)
		if err != nil {
			return nil, err
		}
		out = append(out, f...)
	}
	return out, nil
}
