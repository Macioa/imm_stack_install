package queue

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/injshared"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports injectors/add_queue/inject_queue_names.ts: config/runtime.exs hands imm_queue the
// QUEUE_NAME_PREFIX, GOOGLE_CLOUD_PROJECT and SERVICE_BUS_CONNECTION_STRING that Terraform sets.
// Skipped when the project pins another imm_queue, which may not know the prefix: Terraform then
// keeps the plain names too.

const queueNamesMarker = "QUEUE_NAME_PREFIX"

// InjectQueueNames ports inject_queue_names.
func InjectQueueNames(a appdata.AppData) (string, error) {
	config, _ := os.ReadFile(filepath.Join(a.UmbrellaDir, "config", "config.exs"))
	if !strings.Contains(string(config), components.ImmLibDep("imm_queue")) {
		return "", nil
	}
	block := render("queue_names", tmpl.Vars{"camel": a.AppNameCamel, "MARKER": queueNamesMarker})
	return injshared.InjectBeforeProd(a, injshared.Block{Marker: queueNamesMarker, Block: block}, "inject_queue_names")
}
