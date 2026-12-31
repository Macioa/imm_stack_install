// Package initproj ports commands/immutable_init.ts by rewriting the cached init snapshot.
//
// Flags: -quick, -agents a,b. Projects are Postgres only: there is no -sqlite. There is no -cache: every project installs its deps from the
// bundle the first time and gets its own deps/, _build and node_modules, shared with nothing.
package initproj

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/run"
	"github.com/Macioa/imm_stack_install/internal/settings"
	"github.com/Macioa/imm_stack_install/internal/snapshot"
)

const usage = "Usage: imm_stack_install -init <project_name> [-quick] [-agents claude,cursor,...]"

func Run(args []string) error {
	f := flags.Parse(args)
	pos := flags.Positional(args)
	if len(pos) == 0 {
		return fmt.Errorf(usage)
	}
	// A removed flag must not go unnoticed: -sqlite would otherwise quietly make a Postgres project
	for _, p := range pos {
		if strings.HasPrefix(p, "-") {
			return fmt.Errorf("unknown flag %s (projects are Postgres only, with their own deps: there is no -sqlite or -cache)\n%s", p, usage)
		}
	}
	m, err := snapshot.ReadManifest()
	if err != nil {
		return fmt.Errorf("no init snapshot found, run `imm_stack_install -install` first: %w", err)
	}
	project := names.ProjectName(pos[0])
	cwd, _ := os.Getwd()
	app := appdata.FromSnake(project, cwd, f.DB)
	if _, err := os.Stat(app.UmbrellaDir); err == nil {
		return fmt.Errorf("%s already exists", app.UmbrellaDir)
	}
	start := time.Now()
	gitDomain := promptGitDomain()
	logx.Log(1, "GREEN", "\n Generating "+app.AppNameSnake+" App with Immutable Stack\n")

	if err := timed("write project (snapshot)", func() error { return writeProject(m, app, f) }); err != nil {
		return err
	}
	if err := timed("deps (copy + offline install)", func() error { return installDeps(m, app) }); err != nil {
		return err
	}
	if err := timed("agents (agentsync)", func() error { return linkAgents(app, f.Agents) }); err != nil {
		logx.Log(1, "YELLOW", "AgentSync could not link the agent files: "+err.Error())
	}
	graphifyBackground(app.UmbrellaDir, f.Agents)
	logx.Log(1, "GREEN", "\nInitialization Complete.\n\nGenerated "+project+"_umbrella")
	fmt.Printf("  [time] %-28s %.1fs\n", "total", time.Since(start).Seconds())
	if gitDomain != "" {
		return initGit(app, gitDomain)
	}
	return nil
}

func writeProject(m snapshot.Manifest, app appdata.AppData, f flags.Flags) error {
	r := snapshot.Replacer(m, app.AppNameSnake, app.UmbrellaDir)
	return snapshot.Copy(filepath.Join(home.Snapshot(), "base"), app.UmbrellaDir, r)
}

// installDeps copies the bundle's mix deps and prebuilt dep beams into the project's own deps/ and
// _build, and installs UI packages offline from the bundle's pnpm store, in parallel.
func installDeps(m snapshot.Manifest, app appdata.AppData) error {
	var wg sync.WaitGroup
	errs := make([]error, 3)
	wg.Add(3)
	go func() {
		defer wg.Done()
		errs[0] = timed("  mix deps (copy)", func() error { return snapshot.CopyTree(home.MixDeps(), filepath.Join(app.UmbrellaDir, "deps")) })
	}()
	go func() {
		defer wg.Done()
		src := filepath.Join(home.MixBuild(), m.Toolchain)
		if _, err := os.Stat(src); err == nil {
			errs[1] = timed("  dep beams (copy)", func() error { return snapshot.CopyTree(src, filepath.Join(app.UmbrellaDir, "_build")) })
		}
	}()
	go func() {
		defer wg.Done()
		errs[2] = timed("  pnpm install --offline", func() error {
			_, err := run.Shell(app.AppDir, home.PnpmInstall(), run.Opts{Quiet: true, Caller: "init_deps"})
			return err
		})
	}()
	wg.Wait()
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

var defaultAgentsRe = regexp.MustCompile(`(?m)^default_agents = \[.*\]$`)

// linkAgents sets default_agents like withDefaultAgents and runs the bundled agentsync apply.
func linkAgents(app appdata.AppData, agents []string) error {
	toml := filepath.Join(app.UmbrellaDir, ".agents", "agentsync.toml")
	raw, err := os.ReadFile(toml)
	if err != nil {
		return nil
	}
	quoted := []string{}
	for _, a := range synced(agents) {
		quoted = append(quoted, `"`+a+`"`)
	}
	updated := defaultAgentsRe.ReplaceAllString(string(raw), "default_agents = ["+strings.Join(quoted, ", ")+"]")
	if err := os.WriteFile(toml, []byte(updated), 0o644); err != nil {
		return err
	}
	_, err = run.Shell(app.UmbrellaDir, "agentsync apply", run.Opts{Quiet: true, Caller: "init_agents"})
	return err
}

func synced(agents []string) []string {
	out := []string{"root"}
	for _, a := range agents {
		if a != "root" && !contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// graphifyBackground indexes the project when graphify is installed, without blocking init.
func graphifyBackground(dir string, agents []string) {
	if _, err := exec.LookPath("graphify"); err != nil {
		return
	}
	platforms := map[string]string{"copilot": "vscode"}
	cmds := []string{}
	for _, a := range agents {
		p := platforms[a]
		if p == "" {
			p = a
		}
		cmds = append(cmds, "graphify "+p+" install")
	}
	cmds = append(cmds, "graphify update .")
	cmd := exec.Command("sh", "-c", strings.Join(cmds, " ; "))
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/C", strings.Join(cmds, " & "))
	}
	cmd.Dir = dir
	_ = cmd.Start()
	logx.Log(1, "BLUE", "\n Indexing project with graphify in the background...")
}

// promptGitDomain ports prompts/git.ts: a saved "false" skips git, a saved domain is reused.
func promptGitDomain() string {
	if settings.Has("gitDom") {
		saved := settings.Get("gitDom")
		if saved == "false" {
			return ""
		}
		return saved
	}
	fmt.Print("Enter git domain for remote repository: ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	domain := strings.TrimSpace(line)
	if domain != "" {
		_ = settings.Update(map[string]string{"gitDom": domain})
	}
	return domain
}

// timed prints a step's duration like the TS tool's [time] lines.
func timed(name string, fn func() error) error {
	start := time.Now()
	err := fn()
	fmt.Printf("  [time] %-28s %.1fs%s", name, time.Since(start).Seconds(), fmt.Sprintln())
	return err
}
