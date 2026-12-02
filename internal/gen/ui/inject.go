// Package ui ports composite/add_ui and injectors/add_ui. The new UI app's own files come from
// the init snapshot's UI app, renamed; edits to the live project are ported injectors.
package ui

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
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
	pkg, err := parseOrdered(raw)
	if err != nil {
		return "", err
	}
	app := uiApp(a, ui)
	scripts := pkg.obj("scripts")
	oldKeys := scripts.keys()
	scripts.set("dev:"+ui, "cd "+app+" && vite")
	scripts.set("build:"+ui, "cd "+app+" && tsc -b && vite build")
	scripts.set("test:"+ui, "cd "+app+" && vitest run")
	scripts.set("dev", joinRuns(oldKeys, "dev:", " & "))
	scripts.set("build", joinRuns(oldKeys, "build:", " && "))
	scripts.set("test", joinRuns(oldKeys, "test:", " && "))
	pkg.setRaw("scripts", scripts)
	deps := ordered{}
	deps.set("@fontsource/cinzel", "^5.3.0")
	deps.set("@rive-app/canvas-advanced-lite", "2.26.4")
	for _, kv := range pkg.obj("dependencies") {
		deps.setRaw(kv.k, kv.v)
	}
	pkg.setRaw("dependencies", deps)
	history.File(file, "gen_update_apps_package_json")
	return file, os.WriteFile(file, pkg.marshal(), 0o644)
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

// ordered is a JSON object that keeps key order.
type kv struct {
	k string
	v any
}
type ordered []kv

func (o *ordered) set(k, v string) { o.setRaw(k, v) }

func (o *ordered) setRaw(k string, v any) {
	for i := range *o {
		if (*o)[i].k == k {
			(*o)[i].v = v
			return
		}
	}
	*o = append(*o, kv{k, v})
}

func (o ordered) keys() []string {
	out := []string{}
	for _, e := range o {
		out = append(out, e.k)
	}
	return out
}

func (o ordered) obj(k string) ordered {
	for _, e := range o {
		if v, ok := e.v.(ordered); ok && e.k == k {
			return append(ordered{}, v...)
		}
	}
	return ordered{}
}

func parseOrdered(raw []byte) (ordered, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	o, _ := v.(ordered)
	return o, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := ordered{}
			for dec.More() {
				kt, _ := dec.Token()
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				o = append(o, kv{kt.(string), v})
			}
			_, _ = dec.Token()
			return o, nil
		case '[':
			list := []any{}
			for dec.More() {
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			}
			_, _ = dec.Token()
			return list, nil
		}
	}
	return tok, nil
}

// marshal writes like JSON.stringify(v, null, 2).
func (o ordered) marshal() []byte {
	var b bytes.Buffer
	writeValue(&b, o, "")
	return b.Bytes()
}

func writeValue(b *bytes.Buffer, v any, indent string) {
	in := indent + "  "
	switch t := v.(type) {
	case ordered:
		if len(t) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteString("{\n")
		for i, e := range t {
			key, _ := json.Marshal(e.k)
			b.WriteString(in + string(key) + ": ")
			writeValue(b, e.v, in)
			if i < len(t)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString(indent + "}")
	case []any:
		if len(t) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("[\n")
		for i, e := range t {
			b.WriteString(in)
			writeValue(b, e, in)
			if i < len(t)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString(indent + "]")
	default:
		raw, _ := marshalNoEscape(t)
		b.Write(raw)
	}
}

func marshalNoEscape(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

