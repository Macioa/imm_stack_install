package ui

import (
	"fmt"
	"github.com/Macioa/imm_stack_install/internal/gen/initdocker"
	"github.com/Macioa/imm_stack_install/internal/knowngood"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/authui"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/run"
	"github.com/Macioa/imm_stack_install/internal/snapshot"
)

// SentinelUI is the UI the bundler's -add_ui zqxuiname created (every UI name ends in _ui).
const SentinelUI = "zqxuiname_ui"

// The bundler's sentinel project had one UI, so its added UI took Vite's next port.
const sentinelVitePort = "server: { port: 5174 }"

var vitePortRe = regexp.MustCompile(`server:\s*\{\s*port:\s*(\d+)`)

// nextVitePort ports inject_vite_build_output's nextVitePort.
func nextVitePort(appDir, uiDir string) int {
	entries, _ := os.ReadDir(appDir)
	best := 0
	for _, e := range entries {
		dir := filepath.Join(appDir, e.Name())
		raw, err := os.ReadFile(filepath.Join(dir, "vite.config.ts"))
		if !e.IsDir() || err != nil || dir == uiDir {
			continue
		}
		port := 5173
		if m := vitePortRe.FindStringSubmatch(string(raw)); m != nil {
			port, _ = strconv.Atoi(m[1])
		}
		best = max(best, port)
	}
	if best == 0 {
		return 5173
	}
	return best + 1
}

// writeApp copies the cached add_ui output (the new UI app and its prod dockerfile).
func writeApp(a appdata.AppData, ui string) error {
	m, err := snapshot.ReadManifest()
	if err != nil {
		return fmt.Errorf("no cached add_ui output, run `imm_stack_install -install`: %w", err)
	}
	port := nextVitePort(a.AppDir, filepath.Join(a.AppDir, uiApp(a, ui)))
	r := snapshot.WithPairs(m, a.AppNameSnake, a.UmbrellaDir,
		sentinelVitePort, "server: { port: "+strconv.Itoa(port)+" }",
		strings.ToUpper(SentinelUI), strings.ToUpper(ui),
		names.ToUpperCamel(SentinelUI), names.ToUpperCamel(ui),
		SentinelUI, ui,
	)
	root, files, err := snapshot.GenFiles(a.Database, "add_ui")
	if err != nil {
		return err
	}
	steps, assets := []cmdutil.Step{}, appdata.HasAssetStream(a)
	for _, f := range files {
		if !assets && assetStreamLib[strings.TrimPrefix(r.Replace(filepath.ToSlash(f)), "apps/"+a.AppNameSnake+"/lib/typescript/")] {
			continue
		}
		steps = append(steps, func() (string, error) {
			dest := filepath.Join(a.UmbrellaDir, r.Replace(filepath.FromSlash(f)))
			return dest, snapshot.CopyFile(filepath.Join(root, f), dest, r)
		})
	}
	if err := cmdutil.Parallel(steps...); err != nil || assets {
		return err
	}
	return storeWithoutAssets(a, ui)
}

// assetStreamLib is what gen_asset_stream_lib writes, only for a project with <App>.AssetStream.
var assetStreamLib = map[string]bool{"requests/assetStream.ts": true, "requests/assetStream.test.ts": true, "state/assetStream.ts": true}

var storeAssetParts = regexp.MustCompile(`(?m)^(import .*"@(requests|state)/assetStream";|\s*assetStream: .*[;,]|connectAssetStream\(\w+\);\n)\n`)

// storeWithoutAssets ports gen_store's NO_ASSETS: the cached store without AssetStream's parts.
func storeWithoutAssets(a appdata.AppData, ui string) error {
	file := filepath.Join(a.AppDir, uiApp(a, ui), "src", "store", "index.tsx")
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return os.WriteFile(file, []byte(storeAssetParts.ReplaceAllString(string(raw), "")), 0o644)
}

// AddUi ports immutable_add_ui: cached UI app, live-project injectors, offline install,
// then auth wiring when the project already has auth.
func AddUi(a appdata.AppData, ui string) error {
	if err := writeApp(a, ui); err != nil {
		return err
	}
	err := cmdutil.Parallel(
		func() (string, error) { return UpdateAppsPackageJson(a, ui) },
		func() (string, error) { return InjectCompiler(a, ui) },
		func() (string, error) { return InjectFormatter(a, ui) },
		func() (string, error) { return InjectPageController(a, ui) },
		func() (string, error) { return InjectRouter(a, ui) },
		func() (string, error) { return InjectStaticServing(a, ui) },
		func() (string, error) { return InjectViteSupervisor(a, ui) },
	)
	if err != nil {
		return err
	}
	// A UI is releasable like any component
	_, err = InjectComponentToConfig(a, ui, uiApp(a, ui))
	if err != nil {
		return err
	}
	if err := initdocker.SyncDocker(a); err != nil {
		return err
	}
	if err := knowngood.PnpmInstall(a.AppDir, home.PnpmInstall(), run.Opts{Caller: "add_ui"}); err != nil {
		return err
	}
	if !authui.HasAuthUI(a) {
		return nil
	}
	return authui.AddToUI(filepath.Join(a.AppDir, uiApp(a, ui)), a)
}
