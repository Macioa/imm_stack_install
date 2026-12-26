// Package queue ports generators/add_queue, injectors/add_queue and composite/add_queue.
package queue

import (
	"embed"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/initdocker"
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

// Type is a QueueType: queue | pub_sub | logstream.
type Type = string

// Opts mirrors QueueOpts.
type Opts struct {
	Name string
	Type Type
}

// Types in SUFFIXES key order (findQueueType checks them in this order).
var Types = []Type{"queue", "pub_sub", "logstream"}

var suffixes = map[Type]string{"queue": "queue", "pub_sub": "pubsub", "logstream": "logstream"}

var suffixRe = regexp.MustCompile(`_(queue|pubsub|logstream|worker)$`)

// BaseName: "emails_queue" and "emails" both name the emails queue.
func BaseName(name string) string { return suffixRe.ReplaceAllString(name, "") }

func Component(o Opts) string { return BaseName(o.Name) + "_" + suffixes[o.Type] }

func App(a appdata.AppData, o Opts) string { return a.AppNameSnake + "_" + Component(o) }

func Module(a appdata.AppData, o Opts) string { return names.ToUpperCamel(App(a, o)) }

// FindType: the type of an existing queue, from its app's folder, or "".
func FindType(a appdata.AppData, name string) Type {
	for _, t := range Types {
		if _, err := os.Stat(filepath.Join(a.AppDir, App(a, Opts{name, t}))); err == nil {
			return t
		}
	}
	return ""
}

// LibApp mirrors the TS LibApp: a plain umbrella app (no Application, no endpoint).
type LibApp struct {
	App    string
	Deps   []string
	Caller string
}

func libMixExs(l LibApp) string {
	deps := []string{}
	for _, d := range l.Deps {
		deps = append(deps, "{:"+d+", in_umbrella: true}")
	}
	deps = append(deps, components.ImmLibDep("imm_dep_manager"))
	return render("lib_mix_exs", tmpl.Vars{"appCamel": names.ToUpperCamel(l.App), "app": l.App, "deps": strings.Join(deps, ", ")})
}

// GenLibApp ports gen_lib_app.
func GenLibApp(a appdata.AppData, l LibApp) error {
	dir := filepath.Join(a.AppDir, l.App)
	return cmdutil.Parallel(
		func() (string, error) { return fsgen.Generate(dir, "mix.exs", libMixExs(l), l.Caller) },
		func() (string, error) {
			return fsgen.Generate(dir, ".formatter.exs", render("lib_formatter", nil), l.Caller)
		},
		func() (string, error) {
			return fsgen.Generate(filepath.Join(dir, "test"), "test_helper.exs", "ExUnit.start()\n", l.Caller)
		},
	)
}

// GenQueue ports gen_queue.
func GenQueue(a appdata.AppData, o Opts) error {
	app := App(a, o)
	content := render("queue_ex", tmpl.Vars{"module": Module(a, o), "name": BaseName(o.Name), "type": o.Type})
	return cmdutil.Parallel(
		func() (string, error) { return "", GenLibApp(a, LibApp{app, []string{a.AppNameSnake}, "gen_queue"}) },
		func() (string, error) {
			return fsgen.Generate(filepath.Join(a.AppDir, app, "lib"), app+".ex", content, "gen_queue")
		},
	)
}

func step(fn func() (string, error)) cmdutil.Step { return fn }

// AddQueue ports composite/add_queue: a queue, pub-sub or logstream as its own component.
func AddQueue(a appdata.AppData, given Opts) error {
	o := Opts{BaseName(given.Name), given.Type}
	app := App(a, o)
	logx.Log(2, "BLUE", "\nGenerating "+o.Type+": "+app+"...")
	return cmdutil.Sequence(
		step(func() (string, error) { return "", GenQueue(a, o) }),
		step(func() (string, error) { return "", InjectQueueToCore(a) }),
		step(func() (string, error) { return InjectQueueNames(a) }),
		step(func() (string, error) { return InjectLibAppToUmbrella(a, app) }),
		step(func() (string, error) { return InjectQueueGitignore(a) }),
		step(func() (string, error) { return ui.InjectComponentToConfig(a, Component(o), app) }),
		step(func() (string, error) { return InjectQueueEntry(a, o) }),
		step(func() (string, error) { return "", initdocker.SyncDocker(a) }),
	)
}
