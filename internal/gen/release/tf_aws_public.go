package release

import (
	"slices"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/terraform/tf_aws_public.ts: AWS Terraform for a public release (-public):
// one internet-facing HTTPS load balancer in front of every API and UI. The containers take web
// traffic from it alone. All share its hostname: the first component gets port 443, the others their
// own port, or the next free one when two would share it.

type publicRoute struct {
	component Component
	port      int
}

const (
	httpPort  = 80
	httpsPort = 443
	// Load balancers and target groups take 32 characters
	maxBalancerName = 32
)

func nextFree(taken []int, wanted int) int {
	for slices.Contains(taken, wanted) {
		wanted++
	}
	return wanted
}

// publicRoutes: the load balancer's port for each component with an endpoint
func publicRoutes(endpoints []Component) []publicRoute {
	routes, taken := []publicRoute{}, []int{httpPort, httpsPort}
	for i, c := range endpoints {
		p := httpsPort
		if i > 0 {
			p = nextFree(taken, containerPort(c))
		}
		routes, taken = append(routes, publicRoute{c, p}), append(taken, p)
	}
	return routes
}

func listenerName(c Component) string { return "aws_lb_listener." + c.Name }

func awsPublicRoute(a appdata.AppData, r Release, route publicRoute) string {
	c := route.component
	return render("tf_aws_public_route", tmpl.Vars{
		"name":          c.Name,
		"shortName":     names.ShortName(cloudName(releaseResource(a, r), c.Name), maxBalancerName),
		"containerPort": strconv.Itoa(containerPort(c)),
		"port":          strconv.Itoa(route.port),
	})
}

func awsLoadBalancer(a appdata.AppData, r Release, routes []publicRoute) string {
	name := releaseResource(a, r)
	rules, blocks, ports := []string{ingressRule(fromCallers, httpPort)}, []string{}, []pair{}
	for _, route := range routes {
		rules = append(rules, ingressRule(fromCallers, route.port))
		blocks = append(blocks, awsPublicRoute(a, r, route))
		ports = append(ports, pair{route.component.Name, strconv.Itoa(route.port)})
	}
	return render("tf_aws_public_balancer", tmpl.Vars{
		"name":         name,
		"shortName":    names.ShortName(name, maxBalancerName),
		"ingressRules": strings.Join(rules, "\n"),
		"HTTP":         strconv.Itoa(httpPort),
		"HTTPS":        strconv.Itoa(httpsPort),
		"routes":       strings.Join(blocks, "\n\n"),
		"publicPorts":  attributes(ports, 4),
	})
}

// loadBalanced joins a component's containers to its target group
func loadBalanced(c Component) string {
	return render("tf_aws_public_load_balanced", tmpl.Vars{"component.name": c.Name, "containerPort": strconv.Itoa(containerPort(c))})
}
