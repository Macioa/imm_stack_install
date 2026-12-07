// Package worker ports generators/add_worker, injectors/add_worker and composite/add_worker.
package worker

import (
	"embed"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/initdocker"
	"github.com/Macioa/imm_stack_install/internal/gen/queue"
	"github.com/Macioa/imm_stack_install/internal/gen/ui"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

//go:embed templates/*.tmpl
var templates embed.FS

func render(name string, vars tmpl.Vars) string {
	raw, err := templates.ReadFile("templates/" + name + ".tmpl")
	if err != nil {
		panic(err)
	}
	return tmpl.Must(string(raw), vars)
}

// Component: send_email or send_email_worker -> send_email_worker.
func Component(name string) string { return queue.BaseName(name) + "_worker" }

func App(a appdata.AppData, name string) string { return a.AppNameSnake + "_" + Component(name) }

func Module(a appdata.AppData, name string) string { return names.ToUpperCamel(App(a, name)) }

// GenWorker ports gen_worker.
func GenWorker(a appdata.AppData, name, q string) error {
	app, module := App(a, name), Module(a, name)
	dir := filepath.Join(a.AppDir, app)
	vars := tmpl.Vars{"module": module, "queue": q}
	return cmdutil.Parallel(
		func() (string, error) {
			return "", queue.GenLibApp(a, queue.LibApp{App: app, Deps: []string{a.AppNameSnake}, Caller: "gen_worker"})
		},
		func() (string, error) {
			return fsgen.Generate(filepath.Join(dir, "lib"), app+".ex", render("worker_ex", vars), "gen_worker")
		},
		func() (string, error) {
			return fsgen.Generate(filepath.Join(dir, "test"), app+"_test.exs", render("worker_test", vars), "gen_worker")
		},
	)
}

// --- inject_worker_to_queue ---

// Uncomment: the commented entry add_queue left goes live.
func Uncomment(q string) func(string) string {
	re := regexp.MustCompile(`# (\[id: "` + regexp.QuoteMeta(q) + `",[^\n]*?\]),? # needs a worker[^\n]*`)
	return func(content string) string { return components.ReplaceFirst(re, content, "${1},") }
}

// WithWorker: `workers: [A]` in the queue's entry becomes `workers: [A, B]`.
func WithWorker(q, module string) func(string) string {
	re := regexp.MustCompile(`(\[id:\s*"` + regexp.QuoteMeta(q) + `",[^\[]*?workers:\s*\[)([^\]]*)\]`)
	return func(content string) string {
		return components.ReplaceFirstFunc(re, content, func(g []string) string {
			if strings.Contains(g[2], module) {
				return g[0]
			}
			parts := []string{}
			for _, w := range []string{strings.TrimSpace(g[2]), module} {
				if w != "" {
					parts = append(parts, w)
				}
			}
			return g[1] + strings.Join(parts, ", ") + "]"
		})
	}
}

func InjectWorkerToQueue(a appdata.AppData, q, module string) (string, error) {
	return fsgen.Inject(filepath.Join(a.UmbrellaDir, "config/config.exs"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: func(c string) string { return WithWorker(q, module)(Uncomment(q)(c)) }},
	}, fsgen.InjectOpts{Caller: "inject_worker_to_queue"})
}

// --- composite/add_worker ---

// ensureQueue: without -queue the worker gets a queue of its own, named after it.
func ensureQueue(a appdata.AppData, name, q string) (string, error) {
	if q == "" {
		return queue.BaseName(name), queue.AddQueue(a, queue.Opts{Name: name, Type: "queue"})
	}
	if queue.FindType(a, queue.BaseName(q)) == "" {
		return "", fmt.Errorf("No queue \"%s\": create it with immutable -add_queue %s", q, q)
	}
	return queue.BaseName(q), nil
}

// AddWorker ports composite/add_worker.
func AddWorker(a appdata.AppData, given, queueOpt string) error {
	name := queue.BaseName(given)
	q, err := ensureQueue(a, name, queueOpt)
	if err != nil {
		return err
	}
	app := App(a, name)
	logx.Log(2, "BLUE", "\nGenerating worker: "+app+" for queue "+q+"...")
	return cmdutil.Sequence(
		func() (string, error) { return "", GenWorker(a, name, q) },
		func() (string, error) { return queue.InjectLibAppToUmbrella(a, app) },
		func() (string, error) { return ui.InjectComponentToConfig(a, Component(name), app) },
		func() (string, error) { return InjectWorkerToQueue(a, q, Module(a, name)) },
		func() (string, error) { return "", initdocker.SyncDocker(a) },
	)
}
