package release

import (
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/terraform/tf_gcp_queue.ts: GCP Terraform for queues whose workers run on
// Cloud Run (process_on: :cloud_run): the Pub/Sub topic and its dead-letter topic, each worker's
// scale-to-zero Cloud Run service with its service account, the push subscription that calls it, the
// API enables, and the publish and consume grants.

var gcpApis = []string{"run", "pubsub", "iam", "sqladmin", "servicenetworking", "artifactregistry"}

// accountId: Google takes 6 to 30 lowercase letters, digits and dashes
func accountId(parts ...string) string {
	id := strings.ToLower(cloudName(parts...))
	if len(id) > 30 {
		id = id[:30]
	}
	id = trailingDashes.ReplaceAllString(id, "")
	if len(id) < 6 {
		id += strings.Repeat("0", 6-len(id))
	}
	return id
}

func serviceAccountName(c Component) string { return c.Name + "_sa" }

// subscriptionName: imm_queue routes a push by this name: the queue's, or "<queue>.<worker module>" on a pub_sub
func subscriptionName(q ReleaseQueue, worker Component) string {
	if q.Type == "queue" {
		return q.CloudID
	}
	return q.CloudID + "." + names.ToUpperCamel(worker.App)
}

func topicRef(q ReleaseQueue, suffix string) string {
	if q.Owned {
		return "google_pubsub_topic." + hclName(q.ID) + suffix
	}
	return "data.google_pubsub_topic." + hclName(q.ID) + suffix
}

// gcpBroker: created by the release holding the queue's app; any other release looks them up by name
func gcpBroker(q ReleaseQueue) string {
	v := tmpl.Vars{"hclName": hclName(q.ID), "q.cloudId": q.CloudID}
	if q.Owned {
		return render("tf_gcp_queue_4", v)
	}
	return render("tf_gcp_queue_5", v)
}

func publishGrant(q ReleaseQueue, publisher Component) string {
	return render("tf_gcp_queue_6", tmpl.Vars{
		"hclName": hclName(q.ID), "publisher.name": publisher.Name, "topicRef": topicRef(q, ""), "sa": serviceAccountName(publisher),
	})
}

func publisherAccount(r Release, publisher Component) string {
	return render("tf_gcp_queue_7", tmpl.Vars{"sa": serviceAccountName(publisher), "accountId": accountId(r.Env, publisher.Name)})
}

// vpcAccess: databases are reached on their private addresses
var vpcAccess = render("tf_gcp_queue_8", nil)

func cloudRunWorker(a appdata.AppData, r Release, queues []ReleaseQueue, settings []pair, worker Component) string {
	q := queueOfWorker(queues, worker)
	return render("tf_gcp_queue_9", tmpl.Vars{
		"sa":               serviceAccountName(worker),
		"accountId":        accountId(r.Env, worker.Name),
		"worker.name":      worker.Name,
		"pushAccountId":    accountId(r.Env, worker.Name, "push"),
		"envAppComponent":  cloudName(r.Env, a.AppNameSnake, worker.Name),
		"CONTAINER_PORT":   port,
		"env":              envBlocks(releaseEnv(a, r, worker, settings)),
		"dependsOn":        strings.Join(append([]string{"google_project_service.apis"}, savedSettingsFirst(r, settings)...), ", "),
		"VPC_ACCESS":       vpcAccess,
		"subscriptionName": subscriptionName(q, worker),
		"topicRef":         topicRef(q, ""),
		"topicRefDlq":      topicRef(q, "_dlq"),
	})
}

func projectServices() string {
	apis := []string{}
	for _, api := range gcpApis {
		apis = append(apis, `"`+api+`.googleapis.com"`)
	}
	return render("tf_gcp_queue_10", tmpl.Vars{"apis": strings.Join(apis, ", ")})
}

// gcpQueues: everything the release needs for its off-server queues; "" when it has none
func gcpQueues(a appdata.AppData, r Release, queues []ReleaseQueue, settings []pair) string {
	if len(queues) == 0 {
		return ""
	}
	publishers := []Component{}
	for _, q := range queues {
		for _, p := range q.Publishers {
			if !hasComponent(publishers, &p) {
				publishers = append(publishers, p)
			}
		}
	}
	out := []string{projectServices()}
	for _, q := range queues {
		out = append(out, gcpBroker(q))
	}
	for _, p := range publishers {
		out = append(out, publisherAccount(r, p))
	}
	for _, q := range queues {
		for _, p := range q.Publishers {
			out = append(out, publishGrant(q, p))
		}
	}
	for _, w := range functionWorkers(queues) {
		out = append(out, cloudRunWorker(a, r, queues, settings, w))
	}
	return strings.Join(out, "\n\n")
}
