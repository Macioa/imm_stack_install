// Package components ports the component helpers add_db, add_queue and add_worker share:
// readers/get_components.ts, utils/imm_libs.ts and the injectors/release parts they call
// (inject_component_to_config, inject_packages_to_dep_manager).
package components

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
)

const (
	Components = "config :imm_release_manager"
	Packages   = "config :imm_dep_manager"
)

// indexFrom mirrors JS indexOf(sub, from): a negative from searches from 0.
func indexFrom(s, sub string, from int) int {
	from = max(from, 0)
	if from > len(s) {
		return -1
	}
	i := strings.Index(s[from:], sub)
	if i < 0 {
		return -1
	}
	return from + i
}

// Closing is the index of the bracket that closes the one at open, or -1.
func Closing(text string, open int) int {
	if open < 0 {
		return -1
	}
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

func trimEnd(s string) string { return strings.TrimRightFunc(s, unicode.IsSpace) }

// appendComponent adds `name: value` to the components list starting at at, unless it is there.
func appendComponent(content string, at int, name, app, value string) string {
	open := indexFrom(content, "[", at)
	close := Closing(content, open)
	if open < 0 || close < 0 {
		return content
	}
	list := content[open+1 : close]
	sep := ""
	if strings.TrimSpace(list) != "" {
		sep = ", "
	}
	q := regexp.QuoteMeta
	if regexp.MustCompile(`(^|[\s,\[])`+q(name)+`:\s`).MatchString(list) ||
		strings.Contains(list, ":"+app+",") || strings.Contains(list, ":"+app+"]") ||
		regexp.MustCompile(`:`+q(app)+`\s*$`).MatchString(list) {
		return content
	}
	return trimEnd(content[:close]) + sep + name + ": " + value + content[close:]
}

// WithComponent ports withComponent: value defaults to :app.
func WithComponent(name, app, value string) func(string) string {
	if value == "" {
		value = ":" + app
	}
	return func(content string) string {
		marker := strings.Index(content, Components)
		at := indexFrom(content, "components:", marker)
		if marker < 0 || at < 0 {
			return content
		}
		return appendComponent(content, at, name, app, value)
	}
}

// InjectComponentToConfig ports inject_component_to_config.
func InjectComponentToConfig(a appdata.AppData, name, app, value string) (string, error) {
	return fsgen.Inject(filepath.Join(a.UmbrellaDir, "config/config.exs"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: WithComponent(name, app, value)},
	}, fsgen.InjectOpts{Caller: "inject_component_to_config"})
}
