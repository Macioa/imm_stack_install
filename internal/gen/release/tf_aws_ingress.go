package release

import "strconv"

// Ports generators/release/terraform/tf_aws_ingress.ts: the rules of an AWS security group that let
// web traffic in.

var (
	fromCallers      = pair{"cidr_blocks", "var.ingress_cidrs"}
	fromLoadBalancer = pair{"security_groups", "[aws_security_group.public.id]"}
)

func ingressRule(source pair, port int) string {
	p := strconv.Itoa(port)
	return "  ingress {\n" + attributes([]pair{{"from_port", p}, {"to_port", p}, {"protocol", `"tcp"`}, source}, 4) + "\n  }"
}
