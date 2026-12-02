// Package cmdutil holds what every post-init command shares: app lookup, quick mode,
// parallel steps, one format pass at the end and the history log (utils/quick.ts).
package cmdutil

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

// App reads AppData from the umbrella in the current dir.
func App() (appdata.AppData, error) {
	cwd, _ := os.Getwd()
	app, ok := appdata.Read(cwd)
	if !ok {
		return app, fmt.Errorf("could not find umbrella project, run this command from the umbrella root directory")
	}
	history.SetUmbrella(app.UmbrellaDir)
	fsgen.Umbrella = app.UmbrellaDir
	return app, nil
}

// Quick streams logs to <tool home>/logs/<app>_<command>.log with -quick.
func Quick(args []string, app, command string) {
	if !flags.Parse(args).Quick {
		return
	}
	file := logx.SetFile(filepath.Join(home.Root(), "logs", app+"_"+command+".log"))
	fmt.Println("Logging to " + file)
}

type Step func() (string, error)

// Parallel runs steps together like Promise.all and returns the first error.
func Parallel(steps ...Step) error {
	errs := make([]error, len(steps))
	var wg sync.WaitGroup
	for i, s := range steps {
		wg.Add(1)
		go func() { defer wg.Done(); _, errs[i] = s() }()
	}
	wg.Wait()
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

// Sequence runs steps in order and stops at the first error.
func Sequence(steps ...Step) error {
	for _, s := range steps {
		if _, err := s(); err != nil {
			return err
		}
	}
	return nil
}

// Command wraps a command body: one format pass at the end and the total time (run_command).
func Command(body func() error) error {
	start := time.Now()
	if err := body(); err != nil {
		return err
	}
	t := time.Now()
	_ = fsgen.Flush()
	fmt.Printf("  [time] %-28s %.1fs\n", "format (one pass)", time.Since(t).Seconds())
	fmt.Printf("  [time] %-28s %.1fs\n", "total", time.Since(start).Seconds())
	return nil
}
