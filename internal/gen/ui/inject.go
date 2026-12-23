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
	file := filepath.Join(a.LibDir, "lib/mix/tasks/custom_formatter.ex")
	logx.Log(2, "BLUE", "\nAdding "+app+" to custom formatter...")
	// Projects made before mix format moved into mix.exs list their UIs here; newer ones find them on disk
	if _, err := os.Stat(file); err != nil {
		return "", nil
	}
	return fsgen.Inject(file, []fsgen.Injection{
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

// serveUiMarker, uiAction and serveUi port gen_page_handler's helpers.
const serveUiMarker = "  defp serve_ui(conn, ui) do"

func uiAction(action, ui string) string {
	return "  @doc \"Serves the " + ui + " UI: its built index.html, a redirect to its own server, or 404.\"\n  def " + action + "(conn, _params), do: serve_ui(conn, \"" + ui + "\")\n"
}

func serveUi(a appdata.AppData) string {
	return serveUiMarker + `
    path = Path.join([:code.priv_dir(:` + a.AppNameSnake + `_web), "static", ui, "index.html"])

    cond do
      File.regular?(path) -> conn |> put_resp_content_type("text/html") |> send_file(200, path)
      url = ` + a.AppNameCamel + `.Settings.get("#{String.upcase(ui)}_URL") -> redirect(conn, external: url)
      true -> send_resp(conn, 404, "#{ui} is not served by this release")
    end
  end
`
}

// serveUiWithOlderComment ports SERVE_UI_WITH_OLDER_COMMENT: older controllers have a comment above
// serve_ui, so it is found with or without one.
const serveUiWithOlderComment = `\n(?:  # The UI's build in priv\/static[^\n]*\n(?:  #[^\n]*\n)*)?  defp serve_ui\(conn, ui\) do`

// pageControllerInjection: next to index when the controller has serve_ui; a controller generated
// before serve_ui gets the action and serve_ui before its last end.
func pageControllerInjection(file string, a appdata.AppData, ui string) fsgen.Injection {
	raw, _ := os.ReadFile(file)
	if strings.Contains(string(raw), serveUiMarker) {
		return fsgen.Injection{Kind: fsgen.Before, Pattern: serveUiWithOlderComment, Content: uiAction(ui, ui)}
	}
	return fsgen.Injection{Kind: fsgen.Before, Pattern: `^end\s*$(?![\s\S]*^end\s*$)`, Flags: "m", Content: uiAction(ui, ui) + "\n" + serveUi(a)}
}

// InjectPageController ports inject_ui_to_page_controller_add_ui.
func InjectPageController(a appdata.AppData, ui string) (string, error) {
	logx.Log(2, "BLUE", "\nAdding "+uiApp(a, ui)+" route to page controller (add_ui process)...")
	file := filepath.Join(a.AppDir, a.AppNameSnake+"_web/lib/"+a.AppNameSnake+"_web/controllers/page_controller.ex")
	return fsgen.Inject(file, []fsgen.Injection{pageControllerInjection(file, a, ui)}, fsgen.InjectOpts{Caller: "inject_ui_to_page_controller_add_ui"})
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

const componentsDecl = "config :imm_release_manager"

// closing returns the index of the bracket that closes the one at open.
func closing(text string, open int) int {
	depth := 0
	for i := open; i < len(text); i++ {
		switch text[i] {
		case '[':
			depth++
		case ']':
			depth--
		}
		if depth == 0 {
			return i
		}
	}
	return -1
}

// withComponent ports inject_components_config's withComponent/appendComponent.
func withComponent(name, app, value string) func(string) string {
	return func(c string) string {
		decl := strings.Index(c, componentsDecl)
		if decl < 0 {
			return c
		}
		at := strings.Index(c[decl:], "components:")
		if at < 0 {
			return c
		}
		open := strings.Index(c[decl+at:], "[") + decl + at
		end := closing(c, open)
		if end < 0 {
			return c
		}
		list := c[open+1 : end]
		if regexp.MustCompile(`(^|[\s,\[])`+name+`:\s`).MatchString(list) || strings.Contains(list, ":"+app+",") ||
			strings.Contains(list, ":"+app+"]") || regexp.MustCompile(`:`+app+`\s*$`).MatchString(list) {
			return c
		}
		sep := ""
		if strings.TrimSpace(list) != "" {
			sep = ", "
		}
		return strings.TrimRight(c[:end], " \t\r\n") + sep + name + ": " + value + c[end:]
	}
}

// InjectComponentToConfig ports injectors/release inject_component_to_config (value defaults to :<app>).
func InjectComponentToConfig(a appdata.AppData, name, app string) (string, error) {
	return fsgen.Inject(filepath.Join(a.UmbrellaDir, "config/config.exs"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: withComponent(name, app, ":"+app)},
	}, fsgen.InjectOpts{Caller: "inject_component_to_config"})
}
