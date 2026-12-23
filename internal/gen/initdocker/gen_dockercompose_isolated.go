package initdocker

import (
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/init_docker/gen_dockercompose_isolated.ts.

var stageFiles = map[string]string{
	"elixir_build":   "elixir.dockerfile",
	"elixir_runtime": "elixir.dockerfile",
	"node_runtime":   "node.dockerfile",
}

func stageFile(stage string) string {
	if f, ok := stageFiles[stage]; ok {
		return f
	}
	return "postgres.dockerfile"
}

func stageBuiltOnceService(app, stage string) string {
	args := ""
	if stage == "elixir_build" {
		args = mixEnvArg
	}
	return render("shared_service", tmpl.Vars{"app": app, "stage": stage, "build": indent(2)(sharedBuild(stageFile(stage), stage, args))})
}

func serviceHoldingStage(app, stage string) string {
	if stage == "elixir_build" {
		return app + "_migrate"
	}
	return app + "_" + stage
}

func contexts(app string, c Component) string {
	lines := []string{}
	for _, s := range BaseStages(c) {
		lines = append(lines, s+": service:"+serviceHoldingStage(app, s))
	}
	return strings.Join(lines, "\n")
}

func componentBuild(app string, c Component) string {
	return render("component_build", tmpl.Vars{"file": ComponentFile(c), "name": c.Name, "contexts": indent(4)(contexts(app, c))})
}

func dbHosts(a appdata.AppData, cs []Component) []pair {
	out := []pair{}
	for _, d := range Databases(cs) {
		out = append(out, pair{DbEnvPrefix(a, d) + "_DATABASE_HOST", d.App})
	}
	return out
}

// urlsOfSeparateContainers: web holds no UI here: its UI routes redirect to each UI's container and
// its Swagger signs in on the auth container, each at its <NAME>_URL.
func urlsOfSeparateContainers(cs []Component, c Component) []pair {
	out := []pair{}
	if c.Name != "web" {
		return out
	}
	for i, o := range Runnable(cs) {
		if o.Name != "web" {
			out = append(out, pair{strings.ToUpper(o.Name) + "_URL", "http://localhost:" + strconv.Itoa(ContainerPort+i)})
		}
	}
	return out
}

// appEnv: a UI is a Node server, it reads no settings
func appEnv(a appdata.AppData, cs []Component, c Component) string {
	if c.Kind == "ui" {
		return "environment:\n" + indent(2)(yamlEnv(portEnv(c)))
	}
	return settingsSources(concat(localEnv, dbHosts(a, cs), urlsOfSeparateContainers(cs, c)))
}

func appService(a appdata.AppData, cs []Component, c Component, i int) string {
	return render("app_service", tmpl.Vars{
		"app":           c.App,
		"build":         indent(2)(componentBuild(a.AppNameSnake, c)),
		"env":           indent(2)(appEnv(a, cs, c)),
		"hostPort":      strconv.Itoa(ContainerPort + i),
		"containerPort": strconv.Itoa(containerPort(c)),
		"dependsOn":     indent(2)("depends_on:\n  " + a.AppNameSnake + "_migrate:\n    condition: service_completed_successfully"),
	})
}

func isolatedDbService(a appdata.AppData, c Component, i int) string {
	return render("isolated_db_service", tmpl.Vars{
		"app":      c.App,
		"build":    indent(2)(componentBuild(a.AppNameSnake, c)),
		"env":      indent(4)(yamlEnv(postgresEnv)),
		"hostPort": strconv.Itoa(5432 + i),
	})
}

func isolatedMigrateService(a appdata.AppData, cs []Component) string {
	dbs := []string{}
	for _, d := range Databases(cs) {
		dbs = append(dbs, d.App)
	}
	return render("isolated_migrate_service", tmpl.Vars{
		"app":     a.AppNameSnake,
		"build":   indent(2)(sharedBuild("elixir.dockerfile", "elixir_build", mixEnvArg)),
		"env":     indent(2)(settingsSources(concat(localEnv, dbHosts(a, cs)))),
		"healthy": indent(2)(healthy(dbs)),
	})
}

func isolatedCompose(a appdata.AppData, cs []Component) string {
	app := a.AppNameSnake
	stages, seen := []string{}, map[string]bool{}
	for _, c := range cs {
		for _, s := range BaseStages(c) {
			if !seen[s] && s != "elixir_build" {
				stages = append(stages, s)
			}
			seen[s] = true
		}
	}
	list := []string{isolatedMigrateService(a, cs)}
	for _, s := range stages {
		list = append(list, stageBuiltOnceService(app, s))
	}
	for i, c := range Runnable(cs) {
		list = append(list, appService(a, cs, c, i))
	}
	for i, d := range Databases(cs) {
		list = append(list, isolatedDbService(a, d, i))
	}
	list = append(list, mailpitService(a))
	return render("isolated_compose", tmpl.Vars{
		"header":   header("Isolated: every component in its own container, every database on its own Postgres."),
		"services": services(list),
		"volumes":  joinMap(Databases(cs), "\n", func(c Component) string { return "  " + c.App + "_data:" }),
	})
}

func GenDockerComposeIsolated(a appdata.AppData, cs []Component) (string, error) {
	return fsgen.Generate(a.DockerDir, "compose.isolated.yaml", isolatedCompose(a, cs), "gen_docker_compose_isolated")
}
