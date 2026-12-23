package initdocker

import (
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/init_docker/nginx_conf.ts: the nginx config of the cluster's load balancer,
// every endpoint's port, spread over the nodes.

func endpointServer(nodes []string, port int) string {
	servers := make([]string, len(nodes))
	for i, node := range nodes {
		servers[i] = "  server " + node + ":" + strconv.Itoa(port) + " resolve;"
	}
	return render("nginx_endpoint_server", tmpl.Vars{"port": strconv.Itoa(port), "servers": strings.Join(servers, "\n")})
}

func nginxConf(nodes []string, ports []int) string {
	parts := []string{render("nginx_settings", tmpl.Vars{})}
	for _, port := range ports {
		parts = append(parts, endpointServer(nodes, port))
	}
	return strings.Join(parts, "\n")
}
