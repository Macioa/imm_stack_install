package release

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/names"
)

// Ports readers/get_process_on.ts, with the utils it reads through (utils/brackets.ts,
// utils/comma_list.ts, releaseConfigFile from utils/config_paths.ts and queueComponent from
// generators/add_queue). Where each queue's workers run: the queue entries of config :imm_queue in
// config/config.exs and the env's `config :imm_queue, process_on: [<queue_id>: :lambda | :cloud_run]`
// in config/<env>/config.exs. A queue that is not listed runs on :server.

type QueueEntry struct {
	ID             string
	Type           string
	Handler        string
	MaxConcurrency int
	// worker modules, as listed in workers: [...]
	WorkerModules []string
}

type FunctionQueue struct {
	QueueEntry
	ProcessOn string
	// the component holding the queue's app, when the project declares one
	Queue *Component
	// the components whose module works the queue
	WorkerComponents []Component
}

const DefaultMaxConcurrency = 10

var FunctionProcessOn = []string{"lambda", "cloud_run"}

var (
	// The start of a `[id: "orders", ...]` queue entry, which may span lines
	queueEntryRe = regexp.MustCompile(`\[\s*id:\s*"([^"]+)"`)
	// The list the entries are in, so no other config's `[id: ...]` is taken for a queue
	queueEntriesRe = regexp.MustCompile(`queues_and_streams:\s*\[`)
	// process_on: [orders: :lambda, "reports": :cloud_run] in a config :imm_queue call
	processOnRe   = regexp.MustCompile(`config\s+:imm_queue,[^\[]*?process_on:\s*\[([^\]]*)\]`)
	processPairRe = regexp.MustCompile(`"?(\w+)"?:\s*:(\w+)`)
	queueTypeRe   = regexp.MustCompile(`type:\s*:(\w+)`)
	handlerRe     = regexp.MustCompile(`handler:\s*:(\w+)`)
	maxConcRe     = regexp.MustCompile(`max_concurrency:\s*(\d+)`)
	workersRe     = regexp.MustCompile(`workers:\s*\[([^\]]*)\]`)
)

// closingBracket ports utils/brackets.ts: index of the ] closing the [ at open, or -1
func closingBracket(text string, open int) int {
	depth := 0
	for i := open; i < len(text); i++ {
		switch text[i] {
		case '[':
			depth++
		case ']':
			depth--
		default:
			continue
		}
		if depth == 0 {
			return i
		}
	}
	return -1
}

// jsSlice: String.prototype.slice for the indexes used here (a negative end counts from the end)
func jsSlice(s string, start, end int) string {
	if end < 0 {
		end += len(s)
	}
	if end > len(s) {
		end = len(s)
	}
	if start > len(s) {
		start = len(s)
	}
	if end <= start {
		return ""
	}
	return s[start:end]
}

// commaList ports utils/comma_list.ts: the trimmed items, without blanks
func commaList(text string) []string {
	out := []string{}
	for _, item := range strings.Split(text, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func readIfExists(file string) string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	return string(raw)
}

// releaseConfigFile: the env's config file, or prod's when the env has none
func releaseConfigFile(umbrellaDir, env string) string {
	own := filepath.Join(umbrellaDir, "config", env, "config.exs")
	if _, err := os.Stat(own); err == nil {
		return own
	}
	return filepath.Join(umbrellaDir, "config", "prod", "config.exs")
}

var queueSuffixes = map[string]string{"queue": "queue", "pub_sub": "pubsub", "logstream": "logstream"}
var queueBaseRe = regexp.MustCompile(`_(queue|pubsub|logstream|worker)$`)

// queueComponent ports generators/add_queue queueComponent: emails (queue) -> emails_queue
func queueComponent(name, queueType string) string {
	suffix, ok := queueSuffixes[queueType]
	if !ok {
		suffix = "undefined"
	}
	return queueBaseRe.ReplaceAllString(name, "") + "_" + suffix
}

func configExs(a appdata.AppData) string {
	return readIfExists(filepath.Join(a.UmbrellaDir, "config", "config.exs"))
}

// uncommented: commented lines are not config
func uncommented(config string) string {
	out := []string{}
	for _, line := range strings.Split(config, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func attr(rest string, re *regexp.Regexp) string {
	if m := re.FindStringSubmatch(rest); m != nil {
		return m[1]
	}
	return ""
}

func queueLists(config string) []string {
	out := []string{}
	for _, m := range queueEntriesRe.FindAllStringIndex(config, -1) {
		out = append(out, jsSlice(config, m[1], closingBracket(config, m[1]-1)))
	}
	return out
}

type rawEntry struct{ id, rest string }

// queueEntries: each entry's id, and its text up to the closing bracket
func queueEntries(list string) []rawEntry {
	out := []rawEntry{}
	for _, m := range queueEntryRe.FindAllStringSubmatchIndex(list, -1) {
		out = append(out, rawEntry{list[m[2]:m[3]], jsSlice(list, m[0], closingBracket(list, m[0])+1)})
	}
	return out
}

func toEntry(e rawEntry) QueueEntry {
	queueType, maxConc := attr(e.rest, queueTypeRe), attr(e.rest, maxConcRe)
	if queueType == "" {
		queueType = "queue"
	}
	n := DefaultMaxConcurrency
	if maxConc != "" {
		n, _ = strconv.Atoi(maxConc)
	}
	return QueueEntry{e.id, queueType, attr(e.rest, handlerRe), n, commaList(attr(e.rest, workersRe))}
}

// GetQueueEntries: every live queue entry in config/config.exs
func GetQueueEntries(a appdata.AppData) []QueueEntry {
	out := []QueueEntry{}
	for _, list := range queueLists(uncommented(configExs(a))) {
		for _, e := range queueEntries(list) {
			out = append(out, toEntry(e))
		}
	}
	return out
}

// envConfig: config.exs, then the env's file, as Elixir loads them
func envConfig(a appdata.AppData, env string) string {
	return uncommented(configExs(a) + "\n" + readIfExists(releaseConfigFile(a.UmbrellaDir, env)))
}

// GetProcessOn: queue id => where its workers run; later lines win, as config merges
func GetProcessOn(a appdata.AppData, env string) map[string]string {
	out := map[string]string{}
	for _, m := range processOnRe.FindAllStringSubmatch(envConfig(a, env), -1) {
		for _, p := range processPairRe.FindAllStringSubmatch(m[1], -1) {
			out[p[1]] = p[2]
		}
	}
	return out
}

func queueOf(cs []Component, e QueueEntry) *Component {
	name := queueComponent(e.ID, e.Type)
	for _, c := range cs {
		if c.Name == name {
			return &c
		}
	}
	return nil
}

func workersOf(cs []Component, e QueueEntry) []Component {
	return filter(cs, func(c Component) bool { return has(e.WorkerModules, names.ToUpperCamel(c.App)) })
}

// GetFunctionQueues: the queues whose workers run off the server in env, with their queue and worker components
func GetFunctionQueues(a appdata.AppData, env string, cs []Component) []FunctionQueue {
	processOn := GetProcessOn(a, env)
	out := []FunctionQueue{}
	for _, e := range GetQueueEntries(a) {
		if on := processOn[e.ID]; has(FunctionProcessOn, on) {
			out = append(out, FunctionQueue{e, on, queueOf(cs, e), workersOf(cs, e)})
		}
	}
	return out
}
