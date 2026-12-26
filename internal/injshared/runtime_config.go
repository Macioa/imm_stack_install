package injshared

import (
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
)

// Ports injectors/shared/runtime_config.ts: adds blocks to config/runtime.exs before phx.new's prod
// block, so they apply to every env and stay clear of the release injectors, which rewrite that
// block. A block is added once: never when the file already holds its marker, nor when it has no
// anchor.

// Block mirrors the TS Block type.
type Block struct {
	Marker string
	Block  string
}

// ProdBlock ports PROD_BLOCK.
const ProdBlock = "if config_env() == :prod do\n"

// SettingsLoaded ports SETTINGS_LOADED (JS syntax): the line of runtime.exs that loads
// <App>.Settings; blocks that read a setting go after it.
const SettingsLoaded = `(\w+\.Settings\.load!\([^\n]*__DIR__\)\n)`

// ReleaseHolds ports releaseHolds: true in releases that hold the module; the others (a worker, a
// queue) are not given its settings.
func ReleaseHolds(module string) string { return "Code.ensure_loaded?(" + module + ")" }

// SecretKeyBase ports secretKeyBase: what signs an endpoint's cookies and tokens. Read it only where
// ReleaseHolds the endpoint.
func SecretKeyBase(camel string) string {
	return "secret_key_base: " + camel + `.Settings.fetch!("SECRET_KEY_BASE")`
}

// InsertOnceBefore ports insert_once_before.
func InsertOnceBefore(anchor string, b Block) func(string) string {
	return func(content string) string {
		if strings.Contains(content, b.Marker) || !strings.Contains(content, anchor) {
			return content
		}
		return strings.Replace(content, anchor, b.Block+"\n"+anchor, 1)
	}
}

func runtimeExs(a appdata.AppData) string {
	return filepath.Join(a.UmbrellaDir, "config", "runtime.exs")
}

// InjectBeforeProd ports inject_before_prod.
func InjectBeforeProd(a appdata.AppData, b Block, caller string) (string, error) {
	return RewriteFile(runtimeExs(a), InsertOnceBefore(ProdBlock, b), caller)
}

// InjectAfterSettings ports inject_after_settings: adds a block that reads settings, once, right
// after they load; an error when the project has no loader.
func InjectAfterSettings(a appdata.AppData, b Block, caller string) ([]string, error) {
	return fsgen.EditOnce(runtimeExs(a), b.Marker, SettingsLoaded, "", func(loaded string) string {
		return loaded + b.Block
	}, caller)
}
