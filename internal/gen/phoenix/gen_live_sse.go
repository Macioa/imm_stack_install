package phoenix

// Ports generators/init_phoenix/gen_live_sse.ts: writes a web or API app's `LiveSSE` unless the
// app already has one. Init writes it for the main web app (cached output); gen writes it with an
// entity's live modules for an app that has none, as an add_api app starts without it.

import (
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// GenLiveSse ports gen_live_sse.
func GenLiveSse(t genfile.Target) (string, error) {
	return fsgen.GenerateOnce(filepath.Join(t.WebDir, "lib/"+t.WebLib+"/live"), "live_sse.ex",
		render("init_live_sse", tmpl.Vars{"WebModule": t.WebModule}), "gen_live_sse")
}
