package release

import (
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/terraform/tf_azure_queue.ts: Azure Terraform for queues whose workers run
// on Container Apps (process_on: :container_app): the Service Bus namespace and its queues, the
// access rules, and each worker's app, which has no way in and runs only while its queue has
// messages. Service Bus keeps dead letters itself, in each queue's own dead-letter queue.

// maxNamespaceName: Azure takes 50 characters: these, a dash and a hash of six
const maxNamespaceName = 43

func ownsQueue(queues []ReleaseQueue) bool {
	for _, q := range queues {
		if q.Owned {
			return true
		}
	}
	return false
}

// azureSource: a release that only works the queue looks everything up
func azureSource(queues []ReleaseQueue) string {
	if ownsQueue(queues) {
		return ""
	}
	return "data."
}

func connectionString(queues []ReleaseQueue, rule string) string {
	return azureSource(queues) + "azurerm_servicebus_namespace_authorization_rule." + rule + ".primary_connection_string"
}

// connectionSetting: what imm_queue reaches Service Bus with
func connectionSetting(queues []ReleaseQueue) []pair {
	if len(queues) == 0 {
		return []pair{}
	}
	return []pair{{"SERVICE_BUS_CONNECTION_STRING", connectionString(queues, "app")}}
}

func namespaceName(a appdata.AppData, r Release) string {
	name := cloudName(r.Env, a.AppNameSnake)
	return strings.TrimRight(name[:min(len(name), maxNamespaceName)], "-") + "-${substr(sha1(var.subscription_id), 0, 6)}"
}

func azureNamespace(a appdata.AppData, r Release, queues []ReleaseQueue) string {
	template := "tf_azure_queue_found_namespace"
	if ownsQueue(queues) {
		template = "tf_azure_queue_namespace"
	}
	return render(template, tmpl.Vars{"name": namespaceName(a, r)})
}

func azureQueue(q ReleaseQueue) string {
	return render("tf_azure_queue", tmpl.Vars{"hclName": hclName(q.ID), "cloudId": q.CloudID, "ordered": strconv.FormatBool(q.Ordered)})
}

func workerApp(a appdata.AppData, r Release, queues []ReleaseQueue, settings []pair, worker Component) string {
	q := queueOfWorker(queues, worker)
	return render("tf_azure_queue_variables", tmpl.Vars{"name": worker.Name}) + "\n\n" + containerApp(a, r, worker, appOptions{
		settings: settings,
		scaling: render("tf_azure_queue_scaling", tmpl.Vars{
			"name": worker.Name, "source": azureSource(queues), "cloudId": q.CloudID, "maxConcurrency": strconv.Itoa(q.MaxConcurrency),
		}),
		secrets: "  secret {\n    name  = \"scale-connection\"\n    value = " + connectionString(queues, "scale") + "\n  }",
	})
}

// azureQueues: everything the release needs for its off-server queues; "" when it has none
func azureQueues(a appdata.AppData, r Release, queues []ReleaseQueue, settings []pair) string {
	if len(queues) == 0 {
		return ""
	}
	out := []string{azureNamespace(a, r, queues)}
	for _, q := range queues {
		if q.Owned {
			out = append(out, azureQueue(q))
		}
	}
	for _, w := range functionWorkers(queues) {
		out = append(out, workerApp(a, r, queues, settings, w))
	}
	return strings.Join(out, "\n\n")
}
