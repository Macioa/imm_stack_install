package release

import (
	"strconv"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/terraform/tf_gcp.ts.

func gcpDbHost(db Component) string {
	return "google_sql_database_instance." + db.App + ".private_ip_address"
}

// gcpDatabase: Cloud SQL has pgvector; TimescaleDB is not offered
func gcpDatabase(env string, db Component) string {
	return render("tf_gcp_1", dbVars("gcp", env, db))
}

func internalOnlyIngress(a appdata.AppData, c Component) string {
	if hasEndpoint(a, c) {
		return ""
	}
	return "\n  ingress  = \"INGRESS_TRAFFIC_INTERNAL_ONLY\""
}

func publisherServiceAccount(c Component, queues []ReleaseQueue) string {
	for _, q := range queues {
		if hasComponent(q.Publishers, &c) {
			return "\n    service_account = google_service_account." + serviceAccountName(c) + ".email"
		}
	}
	return ""
}

// gcpService: workers and queues run without requests, so every service keeps one instance up
func gcpService(a appdata.AppData, r Release, queues []ReleaseQueue, c Component) string {
	return render("tf_gcp_4", tmpl.Vars{
		"component.name":          c.Name,
		"envAppComponent":         cloudName(r.Env, a.AppNameSnake, c.Name),
		"internalOnlyIngress":     internalOnlyIngress(a, c),
		"publisherServiceAccount": publisherServiceAccount(c, queues),
		"containerPort":           strconv.Itoa(containerPort(c)),
		"env":                     envBlocks(releaseEnv(a, r, c, gcpDbHost, nil)),
		"VPC_ACCESS":              vpcAccess,
		"dependsOn":               dependsOn(dbSecretsFirst(r), 2),
	})
}

// privateSql: Cloud SQL's private addresses come from a range peered into the VPC
func privateSql(name string) string { return render("tf_gcp_5", tmpl.Vars{"name": name}) }

func tfGcp(a appdata.AppData, r Release, name string) string {
	queues := releaseQueues(a, r, "gcp")
	dbs := Databases(r.Components)
	resources := []string{}
	if len(dbs) > 0 {
		resources = append(resources, privateSql(releaseResource(a, r)))
	}
	for _, db := range dbs {
		resources = append(resources, gcpDatabase(r.Env, db))
	}
	resources = append(resources, dbSecrets(a, r, gcpDbHost))
	for _, c := range serverComponents(r, queues) {
		resources = append(resources, gcpService(a, r, queues, c))
	}
	resources = append(resources, gcpQueues(a, r, queues, gcpDbHost))
	return render("tf_gcp_6", tmpl.Vars{
		"header":             tfHeader("gcp", name),
		"INFISICAL_PROVIDER": infisicalProvider(),
		"SECRET_VARIABLES":   secretVariables(),
		"queueVariables":     queueVariablesBlock(queues),
		"infisical":          infisical(r.Env),
		"dbPasswords":        dbPasswords(a, r.Components),
		"releaseResource":    releaseResource(a, r),
		"resources":          joinNonEmpty(resources, "\n\n"),
	})
}
