package queue

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/textutil"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports injectors/add_queue: inject_queue_to_core, inject_lib_app_to_umbrella, inject_queue_entry.

func replaceAll(file, caller string, fn func(string) string) (string, error) {
	return fsgen.Inject(file, []fsgen.Injection{{Kind: fsgen.Replace, Fn: fn}}, fsgen.InjectOpts{Caller: caller})
}

// --- inject_queue_to_core ---

// WithPackage: imm_queue joins the core app's packages in config :imm_dep_manager.
func WithPackage(app string) func(string) string {
	re := regexp.MustCompile(`(\n(\s*)` + regexp.QuoteMeta(app) + `: \[\n)`)
	return func(content string) string {
		if strings.Contains(content, ":imm_queue,") {
			return content
		}
		return components.ReplaceFirstFunc(re, content, func(g []string) string {
			return g[1] + g[2] + "  " + components.ImmLibDep("imm_queue") + ",\n"
		})
	}
}

var (
	repoChild     = regexp.MustCompile(`(\n(\s*)\w+(\.\w+)*\.Repo,\n)`)
	childrenOpen  = regexp.MustCompile(`children = \[\n`)
	childrenOpenS = regexp.MustCompile(`children = \[\n(\s*)`)
	childrenClose = regexp.MustCompile(`\n(\s*)\](\s*\n\s*Supervisor\.start_link\(children)`)
)

// withQueueChild: ImmQueue starts after the repo, or first once the repo is its own app.
func withQueueChild(content string) string {
	if repoChild.MatchString(content) {
		content = components.ReplaceFirst(childrenOpen, content, "children = ImmQueue.children([\n")
		return components.ReplaceFirst(repoChild, content, "${1}${2}ImmQueue,\n")
	}
	return components.ReplaceFirst(childrenOpenS, content, "children = ImmQueue.children([\n${1}ImmQueue,\n${1}")
}

func WithChildren(content string) string {
	if strings.Contains(content, "ImmQueue.children") {
		return content
	}
	return components.ReplaceFirst(childrenClose, withQueueChild(content), "\n${1}])${2}")
}

// InjectQueueToCore ports inject_queue_to_core.
func InjectQueueToCore(a appdata.AppData) error {
	return cmdutil.Parallel(
		func() (string, error) {
			return replaceAll(filepath.Join(a.UmbrellaDir, "config/config.exs"), "inject_queue_package", WithPackage(a.AppNameSnake))
		},
		func() (string, error) {
			return replaceAll(filepath.Join(a.LibDir, "lib", a.AppNameSnake, "application.ex"), "inject_queue_to_application", WithChildren)
		},
	)
}

// --- inject_lib_app_to_umbrella ---

const ignore = ".imm_queue/"

var appsRe = regexp.MustCompile(`apps:\s*\[([^\]]*)\]`)

// WithApp: `apps: [:app, :app_web]` in the root mix.exs gets the new umbrella app.
func WithApp(app string) func(string) string {
	return func(content string) string {
		if strings.Contains(content, ":"+app+"]") || strings.Contains(content, ":"+app+",") {
			return content
		}
		return components.ReplaceFirstFunc(appsRe, content, func(g []string) string {
			return "apps: [" + strings.TrimSpace(g[1]) + ", :" + app + "]"
		})
	}
}

func InjectLibAppToUmbrella(a appdata.AppData, app string) (string, error) {
	return replaceAll(filepath.Join(a.UmbrellaDir, "mix.exs"), "inject_lib_app_to_umbrella", WithApp(app))
}

func withIgnore(content string) string {
	if strings.Contains(content, ignore) {
		return content
	}
	return strings.TrimRightFunc(content, isSpace) + "\n\n# imm_queue config snapshots, one per node (change checks)\n" + ignore + "\n"
}

func isSpace(r rune) bool { return unicode.IsSpace(r) }

func InjectQueueGitignore(a appdata.AppData) (string, error) {
	return replaceAll(filepath.Join(a.UmbrellaDir, ".gitignore"), "inject_queue_gitignore", withIgnore)
}

// --- inject_queue_entry ---

const (
	marker = "config :imm_queue"
	list   = "queues_and_streams: ["
)

var componentsList = regexp.MustCompile(`config :imm_release_manager,\s*components:\s*\[`)

// endOfComponents: the end of the components list, which holds lists of its own (db: {:my_db, db: []}); 0 when there is none.
func endOfComponents(content string) int {
	loc := componentsList.FindStringIndex(content)
	if loc == nil {
		return 0
	}
	return textutil.ClosingBracket(content, loc[1]-1) + 1
}

// withBlock: after the components list (imm_release_manager), so queues sit with the other
// components. The block points Oban at the main repo, not whichever repo is listed first.
func withBlock(appCamel string) func(string) string {
	return func(content string) string {
		end := endOfComponents(content)
		if strings.Contains(content, marker) || end == 0 {
			return content
		}
		block := render("queue_block", tmpl.Vars{"MARKER": marker, "AppNameCamel": appCamel, "LIST": list})
		return content[:end] + "\n" + block + strings.TrimPrefix(content[end:], "\n")
	}
}

// entryLine: a queue or logstream without a worker stops startup, so it waits commented.
func entryLine(o Opts) string {
	if o.Type == "pub_sub" {
		return `[id: "` + o.Name + `", type: :pub_sub, workers: []],`
	}
	return `# [id: "` + o.Name + `", type: :` + o.Type + `, workers: []], # needs a worker: immutable -add_worker <name> -queue ` + o.Name
}

func WithEntry(appCamel string, o Opts) func(string) string {
	return func(content string) string {
		content = withBlock(appCamel)(content)
		if strings.Contains(content, `id: "`+o.Name+`"`) {
			return content
		}
		return strings.Replace(content, list, list+"\n    "+entryLine(o)+"\n", 1)
	}
}

func InjectQueueEntry(a appdata.AppData, o Opts) (string, error) {
	file := filepath.Join(a.UmbrellaDir, "config/config.exs")
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	if !strings.Contains(string(raw), marker) && endOfComponents(string(raw)) == 0 {
		return "", errors.New("No imm_release_manager components list in config/config.exs to add queues after")
	}
	return replaceAll(filepath.Join(a.UmbrellaDir, "config/config.exs"), "inject_queue_entry", WithEntry(a.AppNameCamel, o))
}
