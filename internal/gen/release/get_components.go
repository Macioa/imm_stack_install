// Package release ports readers/get_components.ts, the init_docker generators that post-init
// commands rerun (docker_names, gen_docker_shared, gen_docker_component, the compose files and
// composite/init_docker's sync_docker), generators/release, injectors/release (the component and
// package injectors) and composite/release. They share one package because the TS modules import
// each other both ways (components, dockerfiles, releases).
package release

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

// Component mirrors the TS Component: a key in config :imm_release_manager, components:.
type Component struct {
	Name    string // web, auth_db, admin
	App     string // its umbrella app (my_app_web, my_app_auth_db)
	Kind    string // db | ui | elixir | mobile
	Aspects []string
}

// web: :my_app_web, auth_db: {:my_app_auth_db, db: [:vector]}, or mobile: {:my_app_mobile, mobile: [:android, :ios]}
var entryRe = regexp.MustCompile(`(\w+):\s*(?::(\w+)|\{:(\w+),\s*db:\s*\[([^\]]*)\]\s*\}|\{:(\w+),\s*mobile:\s*\[[^\]]*\]\s*\})`)

// Closing returns the index of the bracket that closes the one at open, or -1.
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

func indexFrom(s, sub string, from int) int {
	if from < 0 {
		from = 0
	}
	if from > len(s) {
		return -1
	}
	i := strings.Index(s[from:], sub)
	if i < 0 {
		return -1
	}
	return from + i
}

// The list may be on one line or, once formatted, on many: it ends at its own closing bracket
func componentsList(config string) string {
	start := indexFrom(config, "components:", strings.Index(config, Components))
	open := indexFrom(config, "[", start)
	if start < 0 || open < 0 {
		return ""
	}
	end := Closing(config, open)
	if end < 0 {
		return config[open:]
	}
	return config[open : end+1]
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

func isVite(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "vite.config.ts"))
	return err == nil
}

// ParseComponents reads the components declared in config.exs content, in declaration order.
func ParseComponents(config, appDir string) []Component {
	out := []Component{}
	for _, m := range entryRe.FindAllStringSubmatch(componentsList(config), -1) {
		name, app, dbApp, aspects, mobileApp := m[1], m[2], m[3], m[4], m[5]
		switch {
		case mobileApp != "":
			out = append(out, Component{name, mobileApp, "mobile", []string{}})
		case dbApp != "":
			out = append(out, Component{name, dbApp, "db", aspectsOf(aspects)})
		case isVite(filepath.Join(appDir, app)):
			out = append(out, Component{name, app, "ui", []string{}})
		default:
			out = append(out, Component{name, app, "elixir", []string{}})
		}
	}
	return out
}

// GetComponents ports get_components: every component the project declares, in declaration order.
func GetComponents(a appdata.AppData) []Component {
	raw, _ := os.ReadFile(filepath.Join(a.UmbrellaDir, "config", "config.exs"))
	return ParseComponents(string(raw), a.AppDir)
}
