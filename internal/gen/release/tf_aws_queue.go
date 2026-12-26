package release

import (
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/terraform/tf_aws_queue.ts: AWS Terraform for queues whose workers run on
// Lambda (process_on: :lambda): the SQS queue and its dead-letter queue, each Lambda function with its
// image, role, logs and event source mapping, the database access a function needs, and the ECS task
// role that lets server components publish.

func queueRef(q ReleaseQueue) string {
	if q.Owned {
		return "aws_sqs_queue." + hclName(q.ID)
	}
	return "data.aws_sqs_queue." + hclName(q.ID)
}

func assumeRole(service string) string {
	return render("tf_aws_queue_2", tmpl.Vars{"service": service})
}

// awsBroker: created by the release holding the queue's app; any other release looks it up by name
func awsBroker(q ReleaseQueue) string {
	v := tmpl.Vars{"hclName": hclName(q.ID), "q.cloudId": q.CloudID}
	if q.Owned {
		return render("tf_aws_queue_3", v)
	}
	return render("tf_aws_queue_4", v)
}

func publishPolicy(q ReleaseQueue) string {
	if len(q.Publishers) == 0 {
		return ""
	}
	return render("tf_aws_queue_5", tmpl.Vars{"hclName": hclName(q.ID), "q.id": q.ID, "queueRef": queueRef(q)})
}

func taskRoleAndLogs(a appdata.AppData, r Release) string {
	return render("tf_aws_queue_6", tmpl.Vars{"releaseResource": releaseResource(a, r), "assumeRole": assumeRole("ecs-tasks.amazonaws.com")})
}

// awsTls: the image holds the authorities of RDS and of its proxy (docker/shared/elixir.dockerfile)
func awsTls(Component) []pair { return []pair{{"SSL_CA", `"` + awsDbCaFile + `"`}} }

// lambdaDb: functions open many short connections, which the RDS Proxy pools when var.db_proxy is on
var lambdaDb = dbAccess{func(db Component) string {
	return "var.db_proxy ? aws_db_proxy." + db.App + "[0].endpoint : aws_db_instance." + db.App + ".address"
}, awsTls}

// functionPoolSize: each call is one process, so it needs few connections
const functionPoolSize = 2

func lambdaSettings(a appdata.AppData, r Release, queues []ReleaseQueue) []pair {
	pools := []pair{}
	for _, db := range Databases(r.Components) {
		pools = append(pools, pair{DbEnvPrefix(a, db) + "_DATABASE_POOL_SIZE", `"` + strconv.Itoa(functionPoolSize) + `"`})
	}
	return joinPairs(allDbSettings(a, r.Components, lambdaDb), pools, queueSettings(a, r, queues, "aws"))
}

func lambdaVpcAccess(worker Component, withDb bool) (string, string) {
	if !withDb {
		return "", ""
	}
	return render("tf_aws_queue_10", tmpl.Vars{"worker.name": worker.Name}), render("tf_aws_queue_11", nil)
}

func lambdaWorker(a appdata.AppData, r Release, queues []ReleaseQueue, worker Component) string {
	settings := lambdaSettings(a, r, queues)
	policy, config := lambdaVpcAccess(worker, len(Databases(r.Components)) > 0)
	return render("tf_aws_queue_12", tmpl.Vars{
		"worker.name": worker.Name,
		"name":        cloudName(r.Env, a.AppNameSnake, worker.Name),
		"assumeRole":  assumeRole("lambda.amazonaws.com"),
		"vpc.policy":  policy,
		"vpc.config":  config,
		"env":         attributes(releaseEnv(a, r, worker, settings), 6),
		"queueRef":    queueRef(queueOfWorker(queues, worker)),
		"dependsOn":   strings.Join(append([]string{"aws_cloudwatch_log_group." + worker.Name, "aws_iam_role_policy_attachment." + worker.Name + "_sqs"}, savedSettingsFirst(r, settings)...), ", "),
	})
}

func dbProxy(r Release, db Component) string {
	return render("tf_aws_queue_13", tmpl.Vars{"db.app": db.App, "name": cloudName(r.Env, db.App, "proxy"), "assumeRole": assumeRole("rds.amazonaws.com")})
}

// awsQueues: everything the release needs for its off-server queues; "" when it has none
func awsQueues(a appdata.AppData, r Release, queues []ReleaseQueue) string {
	if len(queues) == 0 {
		return ""
	}
	workers := functionWorkers(queues)
	dbs := []Component{}
	if len(workers) > 0 {
		dbs = Databases(r.Components)
	}
	out := []string{render("tf_aws_queue_14", nil)}
	if len(dbs) > 0 {
		out = append(out, render("tf_aws_queue_15", nil))
	}
	if len(serverComponents(r, queues)) > 0 {
		out = append(out, taskRoleAndLogs(a, r))
	}
	for _, q := range queues {
		out = append(out, awsBroker(q))
	}
	for _, q := range queues {
		out = append(out, publishPolicy(q))
	}
	for _, w := range workers {
		out = append(out, lambdaWorker(a, r, queues, w))
	}
	for _, db := range dbs {
		out = append(out, dbProxy(r, db))
	}
	return joinNonEmpty(out, "\n\n")
}
