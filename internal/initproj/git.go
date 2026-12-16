package initproj

import (
	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gitrepo"
)

// initGit ports composite/init: initGitRepository then addGitSubmodules (utils/git.ts, internal/gitrepo).
func initGit(app appdata.AppData, domain string) error {
	if err := gitrepo.InitGitRepository(app.UmbrellaDir, domain); err != nil {
		return err
	}
	return gitrepo.AddGitSubmodules(app.UmbrellaDir, app.AppDir, domain)
}
