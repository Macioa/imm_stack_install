// Package addworker ports commands/immutable_add_worker.ts and composite/add_worker/command.ts.
package addworker

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmd/addqueue"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/queue"
	"github.com/Macioa/imm_stack_install/internal/gen/worker"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/processon"
)

const UsageLine = "-add_worker <worker_name> [-queue <queue_name>] [-process_on lambda|cloud_run|container_app -env <env>] [-quick]   Add a worker app, for -queue or with its own queue"

var usage = []string{
	"Usage: immutable -add_worker <worker_name> [-queue <queue_name>] [-process_on lambda|cloud_run|container_app -env <env>] [-quick]",
	"Example: immutable -add_worker send_email -queue emails",
	"Example: immutable -add_worker resize_image",
	"Example: immutable -add_worker order -queue orders -process_on lambda -env prod",
}

var envNameRe = regexp.MustCompile(`^[a-z0-9_]+$`)

// processOnProblem: why -process_on and -env can't be used together as given, "" when they can.
func processOnProblem(processOn, env string) string {
	switch {
	case processOn == "" || !envNameRe.MatchString(env):
		return strings.Join(usage, "\n")
	case !slices.Contains(processon.FunctionProcessOn, processOn):
		return "-process_on must be one of: " + strings.Join(processon.FunctionProcessOn, ", ")
	}
	return ""
}

// ExitIfBadProcessOn ports exit_if_bad_process_on: both are optional, but each needs the other.
func ExitIfBadProcessOn(processOn, env string) error {
	if processOn == "" && env == "" {
		return nil
	}
	if problem := processOnProblem(processOn, env); problem != "" {
		return errors.New(problem)
	}
	return nil
}

// writeProcessOn: where the queue's workers run in env, only when -process_on is given.
func writeProcessOn(a appdata.AppData, name, q string, f flags.Flags) error {
	if f.ProcessOn == "" || f.Env == "" {
		return nil
	}
	if q == "" {
		q = name
	}
	_, err := worker.InjectProcessOn(a, worker.ProcessOnOpts{Queue: queue.BaseName(q), ProcessOn: f.ProcessOn, Env: f.Env})
	return err
}

// moveWorker ports move_worker: moves an existing worker's queue, changing nothing else.
func moveWorker(a appdata.AppData, name, q string, f flags.Flags) error {
	module, target := worker.Module(a, name), q
	if target == "" {
		for _, e := range processon.GetQueueEntries(a) {
			if slices.Contains(e.WorkerModules, module) {
				target = e.ID
				break
			}
		}
	}
	if err := writeProcessOn(a, name, target, f); err != nil {
		return err
	}
	if target == "" {
		target = name
	}
	logx.Log(1, "GREEN", "\n\nWorker "+name+": queue "+queue.BaseName(target)+" runs on "+f.ProcessOn+" in "+f.Env+".\n")
	return nil
}

// existingQueueName: -queue <name>, the existing queue to work, or "".
func existingQueueName(args []string) string {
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
	name, q, f := nameArg(args), existingQueueName(args), flags.Parse(args)
	if name == "" {
		return components.Usage(usage)
	}
	if err := ExitIfBadProcessOn(f.ProcessOn, f.Env); err != nil {
		return err
	}
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(filepath.Join(app.AppDir, worker.App(app, name))); f.ProcessOn != "" && statErr == nil {
		return moveWorker(app, name, q, f)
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
		if err := writeProcessOn(app, name, q, f); err != nil {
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
