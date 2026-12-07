// Package addworker ports commands/immutable_add_worker.ts and composite/add_worker/command.ts.
package addworker

import (
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmd/addqueue"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/queue"
	"github.com/Macioa/imm_stack_install/internal/gen/worker"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

const UsageLine = "-add_worker <worker_name> [-queue <queue_name>] [-quick]   Add a worker app, for -queue or with its own queue"

var usage = []string{
	"Usage: immutable -add_worker <worker_name> [-queue <queue_name>] [-quick]",
	"Example: immutable -add_worker send_email -queue emails",
	"Example: immutable -add_worker resize_image",
}

// queueArg: -queue <name>, the existing queue to work, or "".
func queueArg(args []string) string {
	for i, a := range args {
		if a == "-queue" {
			if i+1 < len(args) {
				return components.ToSnakeName(args[i+1])
			}
			return ""
		}
	}
	return ""
}

// nameArg: the first positional arg, minus -queue and its value.
func nameArg(args []string) string {
	pos := flags.Positional(args)
	for i, a := range pos {
		if a != "-queue" && (i == 0 || pos[i-1] != "-queue") {
			return components.ToSnakeName(a)
		}
	}
	return ""
}

// ExitIfWorkerTaken ports exit_if_worker_taken.
func ExitIfWorkerTaken(a appdata.AppData, name, q string) error {
	if err := cmdutil.NameInUse([]string{filepath.Join(a.AppDir, worker.App(a, name))}, "Worker", name); err != nil {
		return err
	}
	paths := []string{}
	if q == "" {
		if t := queue.FindType(a, queue.BaseName(name)); t != "" {
			paths = append(paths, filepath.Join(a.AppDir, queue.App(a, queue.Opts{Name: queue.BaseName(name), Type: t})))
		}
	}
	return cmdutil.NameInUse(paths, "Queue (pass -queue to work an existing one)", name)
}

func Run(args []string) error {
	name, q := nameArg(args), queueArg(args)
	if name == "" {
		return components.Usage(usage)
	}
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	if err := ExitIfWorkerTaken(app, name, q); err != nil {
		return err
	}
	cmdutil.Quick(args, app.AppNameSnake, "add_worker")
	which := " with its own queue"
	if q != "" {
		which = " for queue " + q
	}
	logx.Log(1, "GREEN", "\n\n Generating worker: "+name+which+"\n\n")
	err = cmdutil.Command(func() error {
		if err := worker.AddWorker(app, name, q); err != nil {
			return err
		}
		if err := addqueue.DepsGet(app, "add_worker"); err != nil {
			return err
		}
		return history.Write(app.UmbrellaDir, "add_worker_"+name)
	})
	if err != nil {
		return err
	}
	logx.Log(1, "GREEN", "\n\nWorker "+name+" generated.\n")
	return nil
}
