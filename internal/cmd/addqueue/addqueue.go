// Package addqueue ports commands/immutable_add_queue.ts and composite/add_queue/command.ts.
package addqueue

import (
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/queue"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/run"
)

const UsageLine = "-add_queue <queue_name> [-queue | -pubsub | -logstream] [-quick]   Add a queue, pub/sub topic or log stream app"

var usage = []string{
	"Usage: immutable -add_queue <queue_name> [-queue | -pubsub | -logstream] [-quick]",
	"Example: immutable -add_queue emails",
	"Example: immutable -add_queue user_created -pubsub",
}

var types = map[string]queue.Type{"-queue": "queue", "-pubsub": "pub_sub", "-logstream": "logstream"}

// typeArg: the queue type flag given, -queue by default.
func typeArg(args []string) queue.Type {
	for _, a := range args {
		if t, ok := types[a]; ok {
			return t
		}
	}
	return "queue"
}

func nameArg(args []string) string {
	for _, a := range flags.Positional(args) {
		if _, ok := types[a]; !ok {
			return components.ToSnakeName(a)
		}
	}
	return ""
}

// ExitIfQueueTaken ports exit_if_queue_taken.
func ExitIfQueueTaken(a appdata.AppData, name string) error {
	paths := []string{}
	if t := queue.FindType(a, queue.BaseName(name)); t != "" {
		paths = append(paths, filepath.Join(a.AppDir, queue.App(a, queue.Opts{Name: queue.BaseName(name), Type: t})))
	}
	return cmdutil.NameInUse(paths, "Queue", name)
}

// DepsGet runs mix deps.get with SKIP_UI_INSTALL=1, as add_queue and add_worker do after generating.
func DepsGet(a appdata.AppData, caller string) error {
	_, err := run.Shell(a.UmbrellaDir, "mix deps.get", run.Opts{Env: []string{"SKIP_UI_INSTALL=1"}, Caller: caller})
	return err
}

func Run(args []string) error {
	name, typ := nameArg(args), typeArg(args)
	if name == "" {
		return components.Usage(usage)
	}
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	if err := ExitIfQueueTaken(app, name); err != nil {
		return err
	}
	cmdutil.Quick(args, app.AppNameSnake, "add_queue")
	logx.Log(1, "GREEN", "\n\n Generating "+typ+": "+name+"\n\n")
	err = cmdutil.Command(func() error {
		if err := queue.AddQueue(app, queue.Opts{Name: name, Type: typ}); err != nil {
			return err
		}
		if err := DepsGet(app, "add_queue"); err != nil {
			return err
		}
		return history.Write(app.UmbrellaDir, "add_queue_"+name)
	})
	if err != nil {
		return err
	}
	logx.Log(1, "GREEN", "\n\n"+typ+" "+name+" generated. Add a worker: immutable -add_worker <name> -queue "+name+"\n")
	return nil
}
