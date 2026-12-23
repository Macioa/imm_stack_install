package initdocker

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/init_docker/gen_dockercompose_cluster.ts: a docker compose file that runs the
// app as a three node libcluster cluster behind an nginx load balancer, and the load balancer's
// config. libcluster joins the nodes by name (CLUSTER_HOSTS). The server image is built once, and
// migrates once, before the nodes start.
//
// Ports: the load balancer publishes each endpoint's own port, spread over the nodes, and is where
// the browser finds the other endpoints (<NAME>_URL). Each node is also reachable alone, from this
// machine only, 100 host ports apart.
//
// Client IPs: without <App>.Plugs.ClientIp every request would have the load balancer's IP. It
// gets a fixed address, so the nodes trust that one and no other; the client ranges are private,
// as Docker and LAN clients are.

var nodes = []int{1, 2, 3}

const (
	nginxConfFile = "cluster.conf" // NGINX_CONF
	defaultCookie = "immutable_dev_cookie"
	subnet        = "10.213.77"
	nginxIP       = subnet + ".250"
)

func nodeName(n int) string { return "node" + strconv.Itoa(n) }

func clusterHosts() string {
	parts := []string{}
	for _, n := range nodes {
		parts = append(parts, "app@"+nodeName(n))
	}
	return strings.Join(parts, ",")
}

func serviceName(app string, node int) string { return app + "_" + nodeName(node) }

func hostPort(port, node int) int { return port + node*100 }

func endpointUrls(cs []Component) []pair {
	out := []pair{}
	for _, ep := range endpointPorts(cs) {
		if ep.component.Name != "web" {
			out = append(out, pair{strings.ToUpper(ep.component.Name) + "_URL", "http://localhost:" + strconv.Itoa(ep.port)})
		}
	}
	return out
}

var clientIpEnv = []pair{
	{"TRUSTED_PROXIES", nginxIP + ",${TRUSTED_PROXIES:-}"},
	{"CLIENT_IP_HEADER", "${CLIENT_IP_HEADER:-x-real-ip}"},
	{"CLIENT_IP_RANGES", "${CLIENT_IP_RANGES-10.0.0.0/8,172.16.0.0/12,192.168.0.0/16}"},
}

func spoofingWarning(a appdata.AppData) string {
	return "# SECURITY WARNING: IP spoofing. Read " + a.AppNameCamel + ".Plugs.ClientIp and " + a.AppNameCamel + ".ClientIpEnv before setting TRUSTED_PROXIES."
}

func nodeService(app, db string, cs []Component, n int) string {
	mappings := []string{}
	for _, ep := range endpointPorts(cs) {
		mappings = append(mappings, "127.0.0.1:"+strconv.Itoa(hostPort(ep.port, n))+":"+strconv.Itoa(ep.port))
	}
	return render("node_service", tmpl.Vars{
		"service":        serviceName(app, n),
		"app":            app,
		"node":           nodeName(n),
		"DEFAULT_COOKIE": defaultCookie,
		"env":            indent(2)(settingsSources(concat(serverEnv(db), []pair{{"CLUSTER_HOSTS", clusterHosts()}}, endpointUrls(cs), clientIpEnv))),
		"ports":          portMappings(mappings),
	})
}

func nodeServiceNames(app string) []string {
	out := []string{}
	for _, n := range nodes {
		out = append(out, serviceName(app, n))
	}
	return out
}

func nginxService(app string, cs []Component) string {
	lines := []string{}
	for _, name := range nodeServiceNames(app) {
		lines = append(lines, "    - "+name)
	}
	return render("nginx_service", tmpl.Vars{
		"app":          app,
		"IMAGES.nginx": nginxImage,
		"NGINX_CONF":   nginxConfFile,
		"ports":        publishedPorts(cs),
		"nodes":        strings.Join(lines, "\n"),
		"NGINX_IP":     nginxIP,
	})
}

func migrateService(app, db string) string {
	return render("cluster_migrate_service", tmpl.Vars{
		"app":   app,
		"db":    db,
		"build": indent(2)(sharedBuild("elixir.dockerfile", "elixir_server", mixEnvArg)),
		"env":   indent(2)(settingsSources(serverEnv(db))),
	})
}

func clusterCompose(a appdata.AppData, cs []Component) string {
	app := a.AppNameSnake
	db := app + "_db"
	list := []string{migrateService(app, db)}
	for _, n := range nodes {
		list = append(list, nodeService(app, db, cs, n))
	}
	list = append(list, nginxService(app, cs), dbService(db, cs), mailpitService(a))
	return render("cluster_compose", tmpl.Vars{
		"header":          header("Cluster: the single server as " + strconv.Itoa(len(nodes)) + " clustered nodes behind an nginx load balancer, one Postgres holding every database."),
		"spoofingWarning": spoofingWarning(a),
		"services":        services(list),
		"SUBNET":          subnet,
		"db":              db,
	})
}

// GenDockerComposeCluster ports gen_docker_compose_cluster: compose.cluster.yaml and
// nginx/cluster.conf.
func GenDockerComposeCluster(a appdata.AppData, cs []Component) ([]string, error) {
	ports := []int{}
	for _, ep := range endpointPorts(cs) {
		ports = append(ports, ep.port)
	}
	return fsgen.GenerateFiles(fsgen.FileTable{
		{a.DockerDir, "compose.cluster.yaml", clusterCompose(a, cs)},
		{filepath.Join(a.DockerDir, "nginx"), nginxConfFile, nginxConf(nodeServiceNames(a.AppNameSnake), ports)},
	}, "gen_docker_compose_cluster")
}
