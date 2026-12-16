// Package deleterepos ports commands/immutable_delete_repos.ts: deletes the umbrella's repo and
// every child repo (.gitmodules entries plus every app folder). Runs from the umbrella, or from
// its parent folder with the app name.
package deleterepos

import (
	"fmt"
	"os"

	"github.com/Macioa/imm_stack_install/internal/gitrepo"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/settings"
)

func Run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: imm_stack_install -delete_repos <app_name>")
	}
	app := names.ProjectName(args[0])
	domain := settings.Get("gitDom")
	if domain == "" {
		return fmt.Errorf("git domain not found in settings. Set it with: imm_stack_install -settings gitDom: <your_git_domain>")
	}
	cwd, _ := os.Getwd()
	if err := gitrepo.DeleteAppRepositories(app, domain, cwd); err != nil {
		logx.Log(1, "RED", "Failed to delete repositories: "+err.Error())
		return err
	}
	logx.Log(1, "GREEN", "\n\nSuccessfully deleted all repositories for "+app+"\n\n")
	return nil
}
