// Package injshared ports injectors/shared: small edits several injectors share (application.ex
// children, mix deps, umbrella app dirs, whole-file rewrites).
package injshared

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

// ChildrenListStart ports CHILDREN_LIST_START (app_children.ts), JS syntax.
const ChildrenListStart = `children =\s*(?:ImmQueue\.children\(\s*)?\[\s*\n`

// DepsListStart ports DEPS_LIST_START (mix_deps.ts), JS syntax.
const DepsListStart = `(defp deps do\s*\n\s*\[)`

func warnMissingList(child string) {
	logx.Log(1, "RED", "\nCould not find the children list in application.ex: add "+child+" to it by hand.\n")
}

// WithChild ports with_child: adds child at the top of application.ex's children list.
func WithChild(child string) func(string) string {
	return func(content string) string {
		found := fsgen.Test(ChildrenListStart, "", content)
		switch {
		case strings.Contains(content, child):
			return content
		case !found:
			warnMissingList(child)
			return content
		}
		return fsgen.JSReplaceFunc(fsgen.MustRe(ChildrenListStart, ""), "", content, func(start string) string {
			return start + "      " + child + ",\n"
		})
	}
}

// WithMixDep ports with_mix_dep: adds dep at the top of mix.exs deps unless it is there.
func WithMixDep(dep string) func(string) string {
	return func(content string) string {
		if strings.Contains(content, dep) {
			return content
		}
		return fsgen.JSReplaceFunc(fsgen.MustRe(DepsListStart, ""), "", content, func(start string) string {
			return start + "\n      " + dep + ","
		})
	}
}

// ChildAppDir ports child_app_dir: <AppDir>/<app>_<suffix>.
func ChildAppDir(a appdata.AppData, suffix string) string {
	return filepath.Join(a.AppDir, a.AppNameSnake+"_"+suffix)
}

// UiDir ports ui_dir; uiName defaults to "ui".
func UiDir(a appdata.AppData, uiName string) string { return ChildAppDir(a, orDefault(uiName, "ui")) }

// WebDir ports web_dir; webName defaults to "web".
func WebDir(a appdata.AppData, webName string) string {
	return ChildAppDir(a, orDefault(webName, "web"))
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

// WholeFile ports whole_file: an injection that hands the whole file text to edit.
func WholeFile(edit func(string) string) fsgen.Injection {
	return fsgen.Injection{Kind: fsgen.Replace, Pattern: `[\s\S]*`, Fn: edit}
}

// RewriteFile ports rewrite_file: rewrites the whole file through edit.
func RewriteFile(file string, edit func(string) string, caller string) (string, error) {
	return fsgen.Inject(file, []fsgen.Injection{WholeFile(edit)}, fsgen.InjectOpts{Caller: caller})
}

// RewriteIfExists ports rewrite_if_exists: a missing file is left alone ("" returned).
func RewriteIfExists(file string, edit func(string) string, caller string) (string, error) {
	if _, err := os.Stat(file); err != nil {
		return "", nil
	}
	return RewriteFile(file, edit, caller)
}

// EditOnceIfExists ports edit_once_if_exists: rewrites an existing file through edit unless it
// already holds marker.
func EditOnceIfExists(file, marker string, edit func(string) string, caller string) (string, error) {
	return RewriteIfExists(file, func(content string) string {
		if strings.Contains(content, marker) {
			return content
		}
		return edit(content)
	}, caller)
}
