package release

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

// Ports generators/release/gen_release_tfvars.ts: a release's plain Terraform values, written once as
// <release name>.auto.tfvars beside its main.tf: region, project or network, and the batch and
// concurrency overrides, commented. Never secrets: those come from Infisical.

var cloudValues = map[string][]string{
	"aws": {
		`region = "us-east-1"`,
		`# vpc_id     = "vpc-..."       # empty: the account's default VPC`,
		`# subnet_ids = ["subnet-..."]  # empty: that VPC's subnets`,
		`# ingress_cidrs = ["0.0.0.0/0"]`,
		`# certificate_arn = "arn:aws:acm:..."  # required by a -public release`,
		`# public_subnet_ids = ["subnet-..."]   # -public: empty, subnet_ids`,
	},
	"gcp": {
		`region = "us-central1"`,
		`# project    = "my-project"  # empty: the project of the gcloud credentials`,
		`# network    = "default"`,
		`# subnetwork = "default"`,
		`# public_access = true       # anyone may call; false: only callers with a Google login`,
	},
	"azure": {
		`# location = "eastus"`,
		`# subscription_id = "..."`,
		`# ingress_cidrs = ["203.0.113.0/24"]  # who may call; required unless the release is -public`,
	},
}

// webOnly: values that only matter to a release with something to call
var webOnly = regexp.MustCompile(`ingress_cidrs|public_access|certificate_arn|public_subnet_ids`)

func passwordSources(r Release) []string {
	return []string{
		`# Secrets never go here. Database passwords, most specific first:`,
		`#   TF_VAR_db_password (infisical run --env=` + r.Env + ` -- terraform apply),`,
		`#   <PREFIX>_DATABASE_PASSWORD in the Infisical project below, or a generated one.`,
	}
}

func secretValues(r Release) []string {
	required := " (optional)"
	if isProd(r.Env) {
		required = ", all of them from this project (required)"
	}
	out := append([]string{``}, passwordSources(r)...)
	return append(out,
		`# TF_VAR_infisical_client_id and TF_VAR_infisical_client_secret are the machine identity the`,
		`# containers read their settings with`+required+`.`,
		`# infisical_project_id = "..."`,
		`# infisical_env        = "`+r.Env+`"`,
		`# infisical_host       = "https://app.infisical.com"`,
	)
}

func functionValues(queues []ReleaseQueue) []string {
	out := []string{
		`# Function workers (process_on): messages per call and concurrent calls at most`,
		`# batch_size = 1`,
	}
	for _, q := range queues {
		for _, w := range q.Workers {
			out = append(out, "# "+w.Name+"_max_concurrency = "+strconv.Itoa(q.MaxConcurrency))
		}
	}
	return out
}

func containerAppValues(queues []ReleaseQueue) []string {
	workers := functionWorkers(queues)
	if len(workers) == 0 {
		return []string{}
	}
	out := []string{`# Workers on Container Apps (process_on): copies running with an empty queue, and at most`}
	for _, w := range workers {
		out = append(out, "# "+w.Name+"_min_replicas = 0", "# "+w.Name+"_max_replicas = 1")
	}
	return out
}

func queueValues(queues []ReleaseQueue, cloud string) []string {
	switch {
	case len(queues) == 0:
		return []string{}
	case cloud == "azure":
		return append([]string{``}, containerAppValues(queues)...)
	default:
		return append([]string{``}, functionValues(queues)...)
	}
}

func tfvars(a appdata.AppData, r Release, cloud string) string {
	queues := releaseQueues(a, r, cloud)
	web := len(endpointsOf(a, r)) > 0
	lines := []string{
		"# " + TerraformName(r, cloud) + ": plain values, written once by immutable -release, then yours.",
		`# image_tag = "<git sha>"  # set by the image pipeline`,
	}
	for _, line := range cloudValues[cloud] {
		if web || !webOnly.MatchString(line) {
			lines = append(lines, line)
		}
	}
	lines = append(lines, secretValues(r)...)
	lines = append(lines, queueValues(queues, cloud)...)
	lines = append(lines, ``)
	return strings.Join(lines, "\n")
}

// GenReleaseTfvars: <release>__<cloud>.auto.tfvars beside the release's main.tf, once
func GenReleaseTfvars(a appdata.AppData, r Release, cloud string) ([]string, error) {
	return generateOnce(TerraformDir(a, r, cloud), TerraformName(r, cloud)+".auto.tfvars", tfvars(a, r, cloud), "gen_release_tfvars")
}
