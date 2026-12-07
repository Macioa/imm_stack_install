package components

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

// Component ports readers/get_components.ts Component. Kind: db | ui | elixir | mobile.
type Component struct {
	Name    string
	App     string
	Kind    string
	Aspects []string
}

var entryRe = regexp.MustCompile(`(\w+):\s*(?::(\w+)|\{:(\w+),\s*db:\s*\[([^\]]*)\]\s*\}|\{:(\w+),\s*mobile:\s*\[[^\]]*\]\s*\})`)

// componentsList: from `components: [` to its own closing bracket.
func componentsList(config string) string {
	start := indexFrom(config, "components:", strings.Index(config, Components))
	open := indexFrom(config, "[", start)
	if start < 0 || open < 0 {
		return ""
	}
	close := Closing(config, open)
	if close < 0 {
		return ""
	}
	return config[open : close+1]
}

func aspectsOf(list string) []string {
	out := []string{}
	for _, a := range strings.Split(list, ",") {
		if a = strings.TrimPrefix(strings.TrimSpace(a), ":"); a != "" {
			out = append(out, a)
		}
	}
	return out
}

func toComponent(a appdata.AppData, m []string) Component {
	name, app, dbApp, aspects, mobileApp := m[1], m[2], m[3], m[4], m[5]
	switch {
	case mobileApp != "":
		return Component{name, mobileApp, "mobile", []string{}}
	case dbApp != "":
		return Component{name, dbApp, "db", aspectsOf(aspects)}
	case appdata.IsViteProject(filepath.Join(a.AppDir, app)):
		return Component{name, app, "ui", []string{}}
	default:
		return Component{name, app, "elixir", []string{}}
	}
}

// GetComponents ports get_components: every declared component, in declaration order.
func GetComponents(a appdata.AppData) []Component {
	raw, _ := os.ReadFile(filepath.Join(a.UmbrellaDir, "config/config.exs"))
	out := []Component{}
	for _, m := range entryRe.FindAllStringSubmatch(componentsList(string(raw)), -1) {
		out = append(out, toComponent(a, m))
	}
	return out
}
