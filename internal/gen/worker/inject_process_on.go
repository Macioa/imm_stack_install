package worker

import (
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/processon"
	"github.com/Macioa/imm_stack_install/internal/textutil"
)

// Ports injectors/add_worker/inject_process_on.ts: where a queue's workers run in an env,
// `config :imm_queue, process_on: [<queue>: :lambda]` in config/<env>/config.exs, merged into the
// line when there is one. Running it again changes nothing.

// ProcessOnOpts ports ProcessOnOpts.
type ProcessOnOpts struct{ Queue, ProcessOn, Env string }

// processOnLine: the process_on line of the env file, uncommented.
var processOnLine = regexp.MustCompile(`(?m)^config\s+:imm_queue,\s*process_on:\s*\[([^\]]*)\]`)

func withPair(list, q, on string) string {
	pair := q + ": :" + on
	isQueue := regexp.MustCompile(`^"?` + regexp.QuoteMeta(q) + `"?:`)
	pairs := textutil.CommaList(list)
	found := false
	for i, p := range pairs {
		if isQueue.MatchString(p) {
			pairs[i], found = pair, true
		}
	}
	if !found {
		pairs = append(pairs, pair)
	}
	return strings.Join(pairs, ", ")
}

// WithProcessOn merges the queue into the line, or adds the line at the end of the file.
func WithProcessOn(o ProcessOnOpts) func(string) string {
	return func(content string) string {
		m := processOnLine.FindStringSubmatchIndex(content)
		if m == nil {
			return strings.TrimRight(content, " \t\r\n") + "\n\n# Where the queue's workers run in this env; a queue not listed runs on the server\nconfig :imm_queue, process_on: [" + o.Queue + ": :" + o.ProcessOn + "]\n"
		}
		return content[:m[0]] + "config :imm_queue, process_on: [" + withPair(content[m[2]:m[3]], o.Queue, o.ProcessOn) + "]" + content[m[1]:]
	}
}

// InjectProcessOn ports inject_process_on.
func InjectProcessOn(a appdata.AppData, o ProcessOnOpts) (string, error) {
	return fsgen.Inject(processon.ReleaseConfigFile(a.UmbrellaDir, o.Env), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: WithProcessOn(o)},
	}, fsgen.InjectOpts{Caller: "inject_process_on"})
}
