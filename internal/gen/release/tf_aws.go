package release

import (
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/terraform/tf_aws.ts: databases, containers and their env.

func awsDbHost(db Component) string { return "aws_db_instance." + db.App + ".address" }

// awsDatabase: RDS has pgvector; TimescaleDB is not offered, so time series databases need another server
func awsDatabase(env string, db Component) string {
	return render("tf_aws_1", dbVars("aws", env, db))
}

func containerEnv(pairs []pair) string {
	out := []string{}
	for _, p := range pairs {
		out = append(out, `        { name = "`+p[0]+`", value = `+p[1]+` }`)
	}
	return strings.Join(out, ",\n")
}

func webIngressVariable(web bool) string {
	if web {
		return render("tf_aws_3", nil) + "\n\n"
	}
	return ""
}

// webIngress: one rule per port the release's endpoints listen on
func webIngress(endpoints []Component) string {
	out, seen := "", map[int]bool{}
	for _, c := range endpoints {
		p := containerPort(c)
		if !seen[p] {
			out += render("tf_aws_4", tmpl.Vars{"port": strconv.Itoa(p)})
		}
		seen[p] = true
	}
	return out
}

func publisherRoleAndLogs(c Component, publishes bool) (string, string) {
	if !publishes {
		return "", ""
	}
	return render("tf_aws_5", nil), render("tf_aws_6", tmpl.Vars{"component.name": c.Name})
}

func awsService(a appdata.AppData, r Release, queues []ReleaseQueue, c Component) string {
	role, logs := publisherRoleAndLogs(c, len(queues) > 0)
	definition := []pair{
		{"name", `"` + c.Name + `"`},
		{"image", `"${aws_ecr_repository.` + c.Name + `.repository_url}:${var.image_tag}"`},
		{"essential", "true"},
	}
	if hasEndpoint(a, c) {
		definition = append(definition, pair{"portMappings", "[{ containerPort = " + strconv.Itoa(containerPort(c)) + " }]"})
	}
	return render("tf_aws_10", tmpl.Vars{
		"component.name":  c.Name,
		"envAppComponent": cloudName(r.Env, a.AppNameSnake, c.Name),
		"extras.role":     role,
		"extras.logs":     logs,
		"definition":      attributes(definition, 6),
		"env":             containerEnv(releaseEnv(a, r, c, awsDbHost, nil)),
		"dependsOn":       dependsOn(dbSecretsFirst(r), 2),
	})
}

func ecsClusterAndRole(a appdata.AppData, r Release) string {
	return render("tf_aws_11", tmpl.Vars{"releaseResource": releaseResource(a, r), "assumeRole": assumeRole("ecs-tasks.amazonaws.com")})
}

func tfAws(a appdata.AppData, r Release, name string) string {
	queues := releaseQueues(a, r, "aws")
	servers := serverComponents(r, queues)
	endpoints := filter(Runnable(r.Components), func(c Component) bool { return hasEndpoint(a, c) })
	web := len(endpoints) > 0
	host := awsDbHost
	if len(functionWorkers(queues)) > 0 {
		host = lambdaDbHost
	}
	resources := []string{}
	for _, db := range Databases(r.Components) {
		resources = append(resources, awsDatabase(r.Env, db))
	}
	resources = append(resources, dbSecrets(a, r, host))
	for _, c := range servers {
		resources = append(resources, awsService(a, r, queues, c))
	}
	resources = append(resources, awsQueues(a, r, queues))
	cluster := ""
	if len(servers) > 0 {
		cluster = ecsClusterAndRole(a, r) + "\n\n"
	}
	return render("tf_aws_12", tmpl.Vars{
		"header":             tfHeader("aws", name),
		"INFISICAL_PROVIDER": infisicalProvider(),
		"webIngressVariable": webIngressVariable(web),
		"SECRET_VARIABLES":   secretVariables(),
		"queueVariables":     queueVariablesBlock(queues),
		"infisical":          infisical(r.Env),
		"dbPasswords":        dbPasswords(a, r.Components),
		"ecsClusterAndRole":  cluster,
		"releaseResource":    releaseResource(a, r),
		"webIngress":         webIngress(endpoints),
		"resources":          joinNonEmpty(resources, "\n\n"),
	})
}
