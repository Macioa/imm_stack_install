// Package deleterepos ports commands/immutable_delete_repos.ts.
package deleterepos

import (
	"fmt"
	"os"

	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/run"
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
	logx.Log(1, "BLUE", "\nDeleting repositories for app: "+app)
	for _, repo := range []string{app + "_umbrella", app + "_lib", app + "_ui", app + "_web"} {
		if _, err := run.Shell(os.TempDir(), "gh repo delete "+repo+" --yes || true", run.Opts{Caller: "deleteAppRepositories"}); err != nil {
			logx.Log(1, "RED", "Failed to delete repositories: "+err.Error())
			return err
		}
	}
	logx.Log(1, "GREEN", "\n\nSuccessfully deleted all repositories for "+app+"\n")
	return nil
}
