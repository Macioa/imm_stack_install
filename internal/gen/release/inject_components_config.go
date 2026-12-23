package release

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
)

// Ports injectors/release/inject_components_config.ts (inject_component_to_config).

const (
	Components = "config :imm_release_manager"
	Packages   = "config :imm_dep_manager"
)

// appendComponentOnce adds `name: value` to the components list starting at `at`, unless it is already there
func appendComponentOnce(content string, at int, name, app, value string) string {
	open := indexFrom(content, "[", at)
	close := closingBracket(content, open)
	if open < 0 || close < 0 {
		return content
	}
	list := content[open+1 : close]
	sep := ""
	if strings.TrimSpace(list) != "" {
		sep = ", "
	}
	if regexp.MustCompile(`(^|[\s,\[])`+regexp.QuoteMeta(name)+`:\s`).MatchString(list) ||
		strings.Contains(list, ":"+app+",") || strings.Contains(list, ":"+app+"]") ||
		regexp.MustCompile(`:`+regexp.QuoteMeta(app)+`\s*$`).MatchString(list) {
		return content
	}
	return strings.TrimRight(content[:close], " \t\r\n") + sep + name + ": " + value + content[close:]
}

// WithComponent: `components: [web: :app_web]` becomes `components: [web: :app_web, api: :app_api]`.
// An empty value means `:app`.
func WithComponent(name, app, value string) func(string) string {
	if value == "" {
		value = ":" + app
	}
	return func(content string) string {
		c := strings.Index(content, Components)
		at := indexFrom(content, "components:", c)
		if c < 0 || at < 0 {
			return content
		}
		return appendComponentOnce(content, at, name, app, value)
	}
}

// InjectComponentToConfig ports inject_component_to_config. An empty value means `:app`.
func InjectComponentToConfig(a appdata.AppData, name, app, value string) (string, error) {
	return fsgen.Inject(filepath.Join(a.UmbrellaDir, "config", "config.exs"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: WithComponent(name, app, value)},
	}, fsgen.InjectOpts{Caller: "inject_component_to_config"})
}
