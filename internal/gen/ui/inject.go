// Package ui ports composite/add_ui and injectors/add_ui. The new UI app's own files come from
// the init snapshot's UI app, renamed; edits to the live project are ported injectors.
package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/ojson"
)

func uiApp(a appdata.AppData, ui string) string { return a.AppNameSnake + "_" + ui }

// InjectCompiler ports inject_ui_to_custom_compiler.
func InjectCompiler(a appdata.AppData, ui string) (string, error) {
	logx.Log(2, "BLUE", "\nAdding "+uiApp(a, ui)+" to custom compiler...")
	return fsgen.Inject(filepath.Join(a.LibDir, "lib/mix/tasks/custom_compiler.ex"), []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `project_uis\s*=\s*\[`, Content: "      {\"pnpm run build:" + ui + "\", Path.join([app_path, \"./..\", \"" + uiApp(a, ui) + "\"]) |> Path.expand()},\n"},
	}, fsgen.InjectOpts{Caller: "inject_ui_to_custom_compiler"})
}

var (
	containsRe   = `(String\.contains\?\(path, "apps\/[^"]+"\) \|\|)`
	replaceRe    = regexp.MustCompile(`String\.replace\(&1, ~r/\(\.\*\)\{0,1\}apps\\\\/([^/]+)_(.+?)\\\\/`)
	formatDirsRe = regexp.MustCompile(`format_dirs\s*=\s*\[([^\]]+), "[^"]+/lib/typescript"\]\s*\|>\s*Enum\.uniq\(\)`)
)

// InjectFormatter ports inject_ui_to_custom_formatter.
func InjectFormatter(a appdata.AppData, ui string) (string, error) {
	app := uiApp(a, ui)
	logx.Log(2, "BLUE", "\nAdding "+app+" to custom formatter...")
	return fsgen.Inject(filepath.Join(a.LibDir, "lib/mix/tasks/custom_formatter.ex"), []fsgen.Injection{
		{Kind: fsgen.Replace, Pattern: containsRe, Content: `$1 String.contains?(path, "apps/` + app + `") ||`},
		{Kind: fsgen.Replace, Fn: func(c string) string {
			m := replaceRe.FindStringSubmatch(c)
			if m == nil || strings.Contains(m[2], ui) {
				return c
			}
			return strings.Replace(c, m[0], strings.Replace(m[0], m[2], "("+m[2]+"|"+ui+")", 1), 1)
		}},
		{Kind: fsgen.Replace, Fn: func(c string) string {
			m := formatDirsRe.FindStringSubmatch(c)
			if m == nil || strings.Contains(m[1], `"`+app+`"`) {
				return c
			}
			return strings.Replace(c, m[0], "format_dirs = ["+m[1]+", \""+app+"\", \""+a.AppNameSnake+"/lib/typescript\"] |> Enum.uniq()", 1)
		}},
	}, fsgen.InjectOpts{Caller: "inject_ui_to_custom_formatter"})
}

// InjectPageController ports inject_ui_to_page_controller_add_ui.
func InjectPageController(a appdata.AppData, ui string) (string, error) {
	logx.Log(2, "BLUE", "\nAdding "+uiApp(a, ui)+" route to page controller (add_ui process)...")
	content := "  def " + ui + "(conn, _params) do\n    # Serve the static index.html file from " + ui + " directory\n    conn\n    |> put_resp_content_type(\"text/html\")\n" +
		"    |> send_file(200, Path.join([:code.priv_dir(:" + a.AppNameSnake + "_web), \"static\", \"" + ui + "\", \"index.html\"]))\n  end\n\n"
	return fsgen.Inject(filepath.Join(a.AppDir, a.AppNameSnake+"_web/lib/"+a.AppNameSnake+"_web/controllers/page_controller.ex"), []fsgen.Injection{
		{Kind: fsgen.Before, Pattern: `^end\s*$(?![\s\S]*^end\s*$)`, Flags: "m", Content: content},
	}, fsgen.InjectOpts{Caller: "inject_ui_to_page_controller_add_ui"})
}

// InjectRouter ports inject_ui_to_router.
func InjectRouter(a appdata.AppData, ui string) (string, error) {
	logx.Log(2, "BLUE", "\nAdding "+uiApp(a, ui)+" route to router...")
	return fsgen.Inject(filepath.Join(a.AppDir, a.AppNameSnake+"_web/lib/"+a.AppNameSnake+"_web/router.ex"), []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `get\("\/", PageController, :index\)`, Content: "\n    get(\"/" + ui + "\", PageController, :" + ui + ")"},
	}, fsgen.InjectOpts{Caller: "inject_ui_to_router"})
}

// InjectStaticServing ports inject_ui_static_serving (uiStaticPlug before the root plug).
func InjectStaticServing(a appdata.AppData, ui string) (string, error) {
	logx.Log(2, "BLUE", "\nAdding "+uiApp(a, ui)+" static serving to endpoint...")
	root := `plug\(Plug\.Static,\s*\n\s*at:\s*"\/",\s*\n\s*from:\s*:` + a.AppNameSnake + `_web,`
	content := "# Serve " + ui + " assets from subdirectory\n  plug(Plug.Static,\n    at: \"/" + ui + "\",\n    from: {:" + a.AppNameSnake + "_web, \"priv/static/" + ui + "\"},\n    brotli: true,\n    gzip: false\n  )\n\n  "
	return fsgen.Inject(filepath.Join(a.AppDir, a.AppNameSnake+"_web/lib/"+a.AppNameSnake+"_web/endpoint.ex"), []fsgen.Injection{
		{Kind: fsgen.Before, Pattern: root, Content: content},
	}, fsgen.InjectOpts{FormatFirst: true, Caller: "inject_ui_static_serving"})
}

var uiNamesRe = regexp.MustCompile(`@ui_names \[([^\]]*)\]`)

// InjectViteSupervisor ports inject_ui_to_vite_supervisor.
func InjectViteSupervisor(a appdata.AppData, ui string) (string, error) {
	logx.Log(2, "BLUE", "\nAdding "+uiApp(a, ui)+" to Vite supervisor...")
	return fsgen.Inject(filepath.Join(a.AppDir, a.AppNameSnake+"/lib/mix/processes/vite_dev_supervisor.ex"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: func(c string) string {
			m := uiNamesRe.FindStringSubmatch(c)
			if m == nil || strings.Contains(m[1], ui) {
				return c
			}
			list := `"` + ui + `"`
			if m[1] != "" {
				list = m[1] + `, "` + ui + `"`
			}
			loc := uiNamesRe.FindStringIndex(c)
			return c[:loc[0]] + "@ui_names [" + list + "]" + c[loc[1]:]
		}},
	}, fsgen.InjectOpts{Caller: "inject_ui_to_vite_supervisor"})
}

// UpdateAppsPackageJson ports gen_update_apps_package_json (existing file branch).
// Key order follows JS object spread, so the result matches JSON.stringify(..., null, 2).
func UpdateAppsPackageJson(a appdata.AppData, ui string) (string, error) {
	file := filepath.Join(a.AppDir, "package.json")
	logx.Log(2, "BLUE", "\nUpdating centralized apps/package.json for "+uiApp(a, ui)+"...")
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	pkg, err := ojson.Parse(raw)
	if err != nil {
		return "", err
	}
	app := uiApp(a, ui)
	scripts := pkg.Obj("scripts")
	oldKeys := scripts.Keys()
	scripts.Set("dev:"+ui, "cd "+app+" && vite")
	scripts.Set("build:"+ui, "cd "+app+" && tsc -b && vite build")
	scripts.Set("test:"+ui, "cd "+app+" && vitest run")
	scripts.Set("dev", joinRuns(oldKeys, "dev:", " & "))
	scripts.Set("build", joinRuns(oldKeys, "build:", " && "))
	scripts.Set("test", joinRuns(oldKeys, "test:", " && "))
	pkg.SetRaw("scripts", scripts)
	deps := ojson.Object{}
	deps.Set("@fontsource/cinzel", "^5.3.0")
	deps.Set("@rive-app/canvas-advanced-lite", "2.26.4")
	for _, kv := range pkg.Obj("dependencies") {
		deps.SetRaw(kv.K, kv.V)
	}
	pkg.SetRaw("dependencies", deps)
	history.File(file, "gen_update_apps_package_json")
	return file, os.WriteFile(file, pkg.Marshal(), 0o644)
}

// joinRuns uses the script keys from before this UI was added, as the TS does.
func joinRuns(keys []string, prefix, sep string) string {
	runs := []string{}
	for _, k := range keys {
		if strings.HasPrefix(k, prefix) {
			runs = append(runs, "pnpm run "+k)
		}
	}
	return strings.Join(runs, sep)
}
