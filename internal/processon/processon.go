// Package processon ports readers/get_process_on.ts: where each queue's workers run. It reads the
// queue entries of config :imm_queue in config/config.exs and the env's
// `config :imm_queue, process_on: [<queue_id>: :lambda | :cloud_run | :container_app]` in config/<env>/config.exs.
// A queue that is not listed runs on :server. -add_worker writes it; -release reads it.
package processon

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/queue"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/textutil"
)

const DefaultMaxConcurrency = 10

// FunctionProcessOn: the places a queue's workers can run off the server.
var FunctionProcessOn = []string{"lambda", "cloud_run", "container_app"}

// QueueEntry: one `[id: "orders", ...]` entry of queues_and_streams.
type QueueEntry struct {
	ID             string
	Type           string
	Handler        string
	MaxConcurrency int
	Ordered        bool     // messages of one key run one after another
	WorkerModules  []string // as listed in workers: [...]
}

// FunctionQueue: a queue whose workers run off the server in an env, with its components.
type FunctionQueue[C any] struct {
	QueueEntry
	ProcessOn        string
	Queue            *C // the component holding the queue's app, when the project declares one
	WorkerComponents []C
}

var (
	entryRe     = regexp.MustCompile(`\[\s*id:\s*"([^"]+)"`)
	entriesRe   = regexp.MustCompile(`queues_and_streams:\s*\[`)
	processOnRe = regexp.MustCompile(`config\s+:imm_queue,[^\[]*?process_on:\s*\[([^\]]*)\]`)
	pairRe      = regexp.MustCompile(`"?(\w+)"?:\s*:(\w+)`)
	typeRe      = regexp.MustCompile(`type:\s*:(\w+)`)
	handlerRe   = regexp.MustCompile(`handler:\s*:(\w+)`)
	maxConcRe   = regexp.MustCompile(`max_concurrency:\s*(\d+)`)
	orderedRe   = regexp.MustCompile(`ordering:\s*:(partitioned|global)_fifo`)
	workersRe   = regexp.MustCompile(`workers:\s*\[([^\]]*)\]`)
)

func readIfExists(file string) string {
	raw, _ := os.ReadFile(file)
	return string(raw)
}

// ReleaseConfigFile ports utils/config_paths releaseConfigFile: config/<env>/config.exs, or
// config/prod/config.exs for an env without its own folder.
func ReleaseConfigFile(umbrellaDir, env string) string {
	if umbrellaDir == "" {
		umbrellaDir = "."
	}
	own := filepath.Join(umbrellaDir, "config", env, "config.exs")
	if _, err := os.Stat(own); err == nil {
		return own
	}
	return filepath.Join(umbrellaDir, "config", "prod", "config.exs")
}

func configExs(a appdata.AppData) string {
	return readIfExists(filepath.Join(a.UmbrellaDir, "config", "config.exs"))
}

// uncommented: commented lines are not config.
func uncommented(config string) string {
	lines := []string{}
	for _, line := range strings.Split(config, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func attr(rest string, re *regexp.Regexp) string {
	if m := re.FindStringSubmatch(rest); m != nil {
		return m[1]
	}
	return ""
}

// sliceTo mirrors JS text.slice(start, end) where end may be -1 (closingBracket found none).
func sliceTo(text string, start, end int) string {
	if end < 0 {
		end = len(text) + end
	}
	if end < start {
		return ""
	}
	return text[start:end]
}

// queueLists: the inside of each queues_and_streams: [...] list.
func queueLists(config string) []string {
	out := []string{}
	for _, loc := range entriesRe.FindAllStringIndex(config, -1) {
		out = append(out, sliceTo(config, loc[1], textutil.ClosingBracket(config, loc[1]-1)))
	}
	return out
}

func toEntry(id, rest string) QueueEntry {
	typ := attr(rest, typeRe)
	if typ == "" {
		typ = "queue"
	}
	conc := DefaultMaxConcurrency
	if n := attr(rest, maxConcRe); n != "" {
		conc, _ = strconv.Atoi(n)
	}
	return QueueEntry{ID: id, Type: typ, Handler: attr(rest, handlerRe), MaxConcurrency: conc, Ordered: orderedRe.MatchString(rest), WorkerModules: textutil.CommaList(attr(rest, workersRe))}
}

// entries: each entry's id and its text up to the closing bracket.
func entries(list string) []QueueEntry {
	out := []QueueEntry{}
	for _, m := range entryRe.FindAllStringSubmatchIndex(list, -1) {
		out = append(out, toEntry(list[m[2]:m[3]], sliceTo(list, m[0], textutil.ClosingBracket(list, m[0])+1)))
	}
	return out
}

// GetQueueEntries ports get_queue_entries: every live queue entry in config/config.exs.
func GetQueueEntries(a appdata.AppData) []QueueEntry {
	out := []QueueEntry{}
	for _, list := range queueLists(uncommented(configExs(a))) {
		out = append(out, entries(list)...)
	}
	return out
}

// envConfig: config.exs, then the env's file, as Elixir loads them.
func envConfig(a appdata.AppData, env string) string {
	return uncommented(configExs(a) + "\n" + readIfExists(ReleaseConfigFile(a.UmbrellaDir, env)))
}

// GetProcessOn ports get_process_on: queue id => where its workers run in env; later lines win,
// as config merges.
func GetProcessOn(a appdata.AppData, env string) map[string]string {
	out := map[string]string{}
	for _, m := range processOnRe.FindAllStringSubmatch(envConfig(a, env), -1) {
		for _, p := range pairRe.FindAllStringSubmatch(m[1], -1) {
			out[p[1]] = p[2]
		}
	}
	return out
}

// FunctionQueues ports get_function_queues: the queues whose workers run off the server in env,
// with their queue and worker components. key gives a component's name (its config key) and its
// umbrella app, so any component type (e.g. the release's Component) can be passed.
func FunctionQueues[C any](a appdata.AppData, env string, components []C, key func(C) (name, app string)) []FunctionQueue[C] {
	on := GetProcessOn(a, env)
	out := []FunctionQueue[C]{}
	for _, e := range GetQueueEntries(a) {
		if !slices.Contains(FunctionProcessOn, on[e.ID]) {
			continue
		}
		fq := FunctionQueue[C]{QueueEntry: e, ProcessOn: on[e.ID], WorkerComponents: []C{}}
		queueName := queue.Component(queue.Opts{Name: e.ID, Type: e.Type})
		for i, c := range components {
			name, app := key(c)
			if name == queueName && fq.Queue == nil {
				fq.Queue = &components[i]
			}
			if slices.Contains(e.WorkerModules, names.ToUpperCamel(app)) {
				fq.WorkerComponents = append(fq.WorkerComponents, c)
			}
		}
		out = append(out, fq)
	}
	return out
}
