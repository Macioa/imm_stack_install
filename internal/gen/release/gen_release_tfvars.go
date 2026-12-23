package release

import (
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
	},
	"gcp": {
		`region = "us-central1"`,
		`# project    = "my-project"  # empty: the project of the gcloud credentials`,
		`# network    = "default"`,
		`# subnetwork = "default"`,
	},
	"azure": {`# location = "eastus"`, `# subscription_id = "..."`},
}

var cloudsWithoutInfisicalProvider = []string{"azure"}

func passwordSources(cloud string, r Release) []string {
	if has(cloudsWithoutInfisicalProvider, cloud) {
		return []string{`# Secrets never go here. TF_VAR_db_password is every database's password.`}
	}
	return []string{
		`# Secrets never go here. Database passwords, most specific first:`,
		`#   TF_VAR_db_password (infisical run --env=` + r.Env + ` -- terraform apply),`,
		`#   <PREFIX>_DATABASE_PASSWORD in the Infisical project below, or a generated one.`,
	}
}

func secretValues(cloud string, r Release) []string {
	required := " (optional)"
	if isProd(r.Env) {
		required = ", all of them from this project (required)"
	}
	out := append([]string{``}, passwordSources(cloud, r)...)
	return append(out,
		`# TF_VAR_infisical_client_id and TF_VAR_infisical_client_secret are the machine identity the`,
		`# containers read their settings with`+required+`.`,
		`# infisical_project_id = "..."`,
		`# infisical_env        = "`+r.Env+`"`,
		`# infisical_host       = "https://app.infisical.com"`,
	)
}

func queueValues(queues []ReleaseQueue) []string {
	if len(queues) == 0 {
		return []string{}
	}
	out := []string{
		``,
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

func tfvars(a appdata.AppData, r Release, cloud string) string {
	queues := releaseQueues(a, r, cloud)
	web := len(filter(Runnable(r.Components), func(c Component) bool { return hasEndpoint(a, c) })) > 0
	lines := []string{
		"# " + TerraformName(r, cloud) + ": plain values, written once by immutable -release, then yours.",
		`# image_tag = "<git sha>"  # set by the image pipeline`,
	}
	for _, line := range cloudValues[cloud] {
		if web || !strings.Contains(line, "ingress_cidrs") {
			lines = append(lines, line)
		}
	}
	lines = append(lines, secretValues(cloud, r)...)
	lines = append(lines, queueValues(queues)...)
	lines = append(lines, ``)
	return strings.Join(lines, "\n")
}

// GenReleaseTfvars: <release>__<cloud>.auto.tfvars beside the release's main.tf, once
func GenReleaseTfvars(a appdata.AppData, r Release, cloud string) ([]string, error) {
	return generateOnce(TerraformDir(a, r, cloud), TerraformName(r, cloud)+".auto.tfvars", tfvars(a, r, cloud), "gen_release_tfvars")
}
