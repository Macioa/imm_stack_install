package initproj

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/run"
)

// initGit ports utils/git.ts initGitRepository + addGitSubmodules.
func initGit(app appdata.AppData, domain string) error {
	base := strings.TrimSuffix(domain, ".git")
	project := filepath.Base(app.UmbrellaDir)
	remote := base + "/" + project + ".git"
	logx.Log(1, "BLUE", "\nInitializing git repository...")
	soft := run.Opts{ResolveOnError: true, Caller: "git"}
	_ = run.All(app.UmbrellaDir, []string{
		"git ls-remote " + remote + " || true",
		"gh repo create " + project + " --private --confirm || true",
	}, soft)
	if err := run.All(app.UmbrellaDir, []string{
		"git init", "git add .", `git commit -m "Initial commit"`,
		"git remote add origin " + remote, "git push -u origin master",
	}, run.Opts{Caller: "git"}); err != nil {
		return err
	}
	return addSubmodules(app, base)
}

func addSubmodules(app appdata.AppData, base string) error {
	logx.Log(1, "BLUE", "\nSetting up git submodules...")
	entries, _ := os.ReadDir(app.AppDir)
	tmp := os.TempDir()
	add := []string{}
	rm := []string{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := e.Name()
		repo := dir
		if dir == app.AppNameSnake {
			repo = app.AppNameSnake + "_lib"
		}
		url := base + "/" + repo + ".git"
		path := filepath.ToSlash(filepath.Join(app.AppDir, dir))
		_, _ = run.Shell(tmp, "gh repo create "+repo+" --private --confirm || true", run.Opts{ResolveOnError: true, Caller: "git"})
		if err := run.All(tmp, []string{
			"cd " + path + " && rm -rf .git",
			"cd " + path + " && git init",
			"cd " + path + " && git remote add origin " + url,
			"cd " + path + " && git add .",
			"cd " + path + ` && git commit -m "Initial commit"`,
			"cd " + path + " && git push -u origin master",
		}, run.Opts{Caller: "git"}); err != nil {
			return err
		}
		rm = append(rm, "git rm -r --cached apps/"+dir+" || true")
		add = append(add, "git submodule add "+url+" apps/"+dir)
	}
	cmds := append(append(rm, add...), `git commit -m "Add app submodules"`, "git push -u origin master")
	return run.All(app.UmbrellaDir, cmds, run.Opts{Caller: "git"})
}
