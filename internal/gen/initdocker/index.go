package initdocker

import (
	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/initconfigs"
)

// SyncDocker ports sync_docker: every component's dockerfile (new ones only) and the three
// compose files, from config :imm_release_manager, components:, and the README's apps (sync_readme).
func SyncDocker(a appdata.AppData) error {
	cs := components.GetComponents(a)
	svc := Servable(cs)
	steps := []cmdutil.Step{}
	for _, c := range cs {
		steps = append(steps, func() (string, error) { _, err := GenDockerComponent(a, c); return "", err })
	}
	steps = append(steps,
		func() (string, error) { return GenDockerCompose(a, svc) },
		func() (string, error) { _, err := GenDockerComposeCluster(a, svc); return "", err },
		func() (string, error) { return GenDockerComposeIsolated(a, svc) },
		func() (string, error) { return initconfigs.SyncReadme(a) },
	)
	return cmdutil.Parallel(steps...)
}
