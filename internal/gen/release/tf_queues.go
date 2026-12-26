package release

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/processon"
)

// Ports generators/release/terraform/tf_queues.ts: the queues a release touches on a cloud when
// their workers run off the server (process_on): which release owns the broker, which components
// publish and which workers run as functions.

// FunctionQueue: a queue whose workers run off the server in an env (readers/get_process_on.ts,
// internal/processon), with the release's components.
type FunctionQueue = processon.FunctionQueue[Component]

func componentKey(c Component) (string, string) { return c.Name, c.App }

// GetFunctionQueues ports get_function_queues for the release's components.
func GetFunctionQueues(a appdata.AppData, env string, cs []Component) []FunctionQueue {
	return processon.FunctionQueues(a, env, cs, componentKey)
}

type ReleaseQueue struct {
	FunctionQueue
	// its name on the cloud: the queue id, after the env when the project reads QUEUE_NAME_PREFIX
	CloudID string
	// the release holds the queue's app: it creates the broker; other releases look it up
	Owned bool
	// the queue's workers in this release, run as functions
	Workers []Component
	// the release's server components: they publish when the release owns the queue
	Publishers []Component
}

var cloudOf = map[string]string{"lambda": "aws", "cloud_run": "gcp", "container_app": "azure"}

func hasComponent(cs []Component, c *Component) bool {
	if c == nil {
		return false
	}
	for _, x := range cs {
		if x.Name == c.Name {
			return true
		}
	}
	return false
}

// functionWorkers: the worker components of a release that run as functions
func functionWorkers(queues []ReleaseQueue) []Component {
	out := []Component{}
	for _, q := range queues {
		out = append(out, q.Workers...)
	}
	return out
}

const prefixSetting = "QUEUE_NAME_PREFIX"

// namePrefix: a project made before its runtime.exs read the setting keeps the plain names its app uses
func namePrefix(a appdata.AppData, r Release) string {
	runtime, _ := os.ReadFile(filepath.Join(a.UmbrellaDir, "config", "runtime.exs"))
	if !strings.Contains(string(runtime), prefixSetting) {
		return ""
	}
	return cloudName(r.Env) + "-"
}

// queueSettings: what the app needs to find its queues, when it reads them: the name prefix, and
// Google's project
func queueSettings(a appdata.AppData, r Release, queues []ReleaseQueue, cloud string) []pair {
	prefix := namePrefix(a, r)
	if len(queues) == 0 || prefix == "" {
		return []pair{}
	}
	out := []pair{{prefixSetting, `"` + prefix + `"`}}
	if cloud == "gcp" {
		out = append(out, pair{"GOOGLE_CLOUD_PROJECT", "local.project"})
	}
	return out
}

func toReleaseQueue(r Release, prefix string, q FunctionQueue) ReleaseQueue {
	workers := filter(r.Components, func(c Component) bool { return hasComponent(q.WorkerComponents, &c) })
	return ReleaseQueue{q, prefix + q.ID, hasComponent(r.Components, q.Queue), workers, []Component{}}
}

// serverComponents: the release's components that run as servers: all but the workers that run as functions
func serverComponents(r Release, queues []ReleaseQueue) []Component {
	workers := functionWorkers(queues)
	return filter(Runnable(r.Components), func(c Component) bool { return !hasComponent(workers, &c) })
}

// releaseQueues: the release's off-server queues on cloud: those whose queue or a worker is in the release
func releaseQueues(a appdata.AppData, r Release, cloud string) []ReleaseQueue {
	queues, prefix := []ReleaseQueue{}, namePrefix(a, r)
	for _, fq := range GetFunctionQueues(a, r.Env, GetComponents(a)) {
		if cloudOf[fq.ProcessOn] != cloud {
			continue
		}
		if q := toReleaseQueue(r, prefix, fq); q.Owned || len(q.Workers) > 0 {
			queues = append(queues, q)
		}
	}
	servers := serverComponents(r, queues)
	for i := range queues {
		if queues[i].Owned {
			queues[i].Publishers = servers
		}
	}
	return queues
}

// queueWarning: why an off-server queue is missing from the Terraform on cloud, "" when it is all there
func queueWarning(r Release, cloud string, q FunctionQueue) string {
	wanted := cloudOf[q.ProcessOn]
	if wanted != cloud {
		return "queue " + q.ID + " has process_on: :" + q.ProcessOn + ", which needs -cloud " + wanted + ", not " + cloud + ": its worker is written as a server."
	}
	if hasComponent(r.Components, q.Queue) {
		return ""
	}
	name := q.ID + "_queue"
	if q.Queue != nil && q.Queue.Name != "" {
		name = q.Queue.Name
	}
	return "this release looks up queue " + q.ID + " and does not create it: first apply a release holding " + name + ", with the components that publish to it."
}

// QueueWarnings: the warnings for the off-server queues whose workers are in the release
func QueueWarnings(a appdata.AppData, r Release, cloud string) []string {
	out := []string{}
	for _, q := range GetFunctionQueues(a, r.Env, GetComponents(a)) {
		inRelease := filter(q.WorkerComponents, func(c Component) bool { return hasComponent(r.Components, &c) })
		if len(inRelease) == 0 {
			continue
		}
		if w := queueWarning(r, cloud, q); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// queueOfWorker: the queue a function worker works
func queueOfWorker(queues []ReleaseQueue, worker Component) ReleaseQueue {
	for _, q := range queues {
		if hasComponent(q.Workers, &worker) {
			return q
		}
	}
	return ReleaseQueue{}
}
