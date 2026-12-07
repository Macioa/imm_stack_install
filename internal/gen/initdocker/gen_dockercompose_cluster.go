package initdocker

import (
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/init_docker/gen_dockercompose_cluster.ts.

var nodes = []int{1, 2, 3}

const defaultCookie = "immutable_dev_cookie"

func nodeName(n int) string { return "node" + strconv.Itoa(n) }

func clusterHosts() string {
	parts := []string{}
	for _, n := range nodes {
		parts = append(parts, "app@"+nodeName(n))
	}
	return strings.Join(parts, ",")
}

func nodeService(app, db string, cs []Component, n int) string {
	lines := []string{}
	for _, ep := range endpointPorts(cs) {
		lines = append(lines, `    - "`+strconv.Itoa(ep.port+(n-1)*100)+":"+strconv.Itoa(ep.port)+`"`)
	}
	return render("node_service", tmpl.Vars{
		"app":            app,
		"node":           nodeName(n),
		"DEFAULT_COOKIE": defaultCookie,
		"env":            indent(4)(yamlEnv(concat(serverEnv(db, cs), []pair{{"CLUSTER_HOSTS", clusterHosts()}}))),
		"ports":          strings.Join(lines, "\n"),
	})
}

func clusterMigrateService(app, db string, cs []Component) string {
	return render("cluster_migrate_service", tmpl.Vars{
		"app":   app,
		"db":    db,
		"build": indent(2)(sharedBuild("elixir.dockerfile", "elixir_server", mixEnvArg)),
		"env":   indent(4)(yamlEnv(serverEnv(db, cs))),
	})
}

func clusterCompose(a appdata.AppData, cs []Component) string {
	app := a.AppNameSnake
	db := app + "_db"
	list := []string{clusterMigrateService(app, db, cs)}
	for _, n := range nodes {
		list = append(list, nodeService(app, db, cs, n))
	}
	list = append(list, dbService(db, cs), mailpitService(a))
	return render("cluster_compose", tmpl.Vars{
		"header":   header("Cluster: the single server as " + strconv.Itoa(len(nodes)) + " clustered nodes, one Postgres holding every database."),
		"services": services(list),
		"db":       db,
	})
}

func GenDockerComposeCluster(a appdata.AppData, cs []Component) (string, error) {
	return fsgen.Generate(a.DockerDir, "compose.cluster.yaml", clusterCompose(a, cs), "gen_docker_compose_cluster")
}
