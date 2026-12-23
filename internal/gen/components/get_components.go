package components

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/textutil"
)

// Component ports readers/get_components.ts Component: a release component with its kind, database
// aspects and endpoint port. Kind: db | ui | elixir | mobile.
type Component struct {
	Name    string
	App     string
	Kind    string
	Aspects []string
	// Port: the port its endpoint listens on unless a setting changes it; 0 without an endpoint
	Port int
}

var entryRe = regexp.MustCompile(`(\w+):\s*(?::(\w+)|\{:(\w+),\s*db:\s*\[([^\]]*)\]\s*\}|\{:(\w+),\s*mobile:\s*\[[^\]]*\]\s*\})`)

// componentsList: from `components: [` to its own closing bracket.
func componentsList(config string) string {
	start := indexFrom(config, "components:", strings.Index(config, Components))
	open := indexFrom(config, "[", start)
	if start < 0 || open < 0 {
		return ""
	}
	close := textutil.ClosingBracket(config, open)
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

// endpointPort: config :my_app_auth, AuthWeb.Endpoint, http: [port: String.to_integer(...get("AUTH_PORT", "4001"))]
func endpointPort(runtime, app string) int {
	m := regexp.MustCompile(`config :` + app + `, [\w.]+,\s*http: \[port: String\.to_integer\([^"]*"\w+", "(\d+)"\)`).FindStringSubmatch(runtime)
	if m == nil {
		return 0
	}
	port, _ := strconv.Atoi(m[1])
	return port
}

func toComponent(a appdata.AppData, runtime string, m []string) Component {
	name, app, dbApp, aspects, mobileApp := m[1], m[2], m[3], m[4], m[5]
	switch {
	case mobileApp != "":
		return Component{Name: name, App: mobileApp, Kind: "mobile", Aspects: []string{}}
	case dbApp != "":
		return Component{Name: name, App: dbApp, Kind: "db", Aspects: aspectsOf(aspects)}
	case appdata.IsViteProject(filepath.Join(a.AppDir, app)):
		return Component{Name: name, App: app, Kind: "ui", Aspects: []string{}}
	default:
		return Component{Name: name, App: app, Kind: "elixir", Aspects: []string{}, Port: endpointPort(runtime, app)}
	}
}

// GetComponents ports get_components: every declared component, in declaration order.
func GetComponents(a appdata.AppData) []Component {
	raw, _ := os.ReadFile(filepath.Join(a.UmbrellaDir, "config", "config.exs"))
	runtime, _ := os.ReadFile(filepath.Join(a.UmbrellaDir, "config", "runtime.exs"))
	out := []Component{}
	for _, m := range entryRe.FindAllStringSubmatch(componentsList(string(raw)), -1) {
		out = append(out, toComponent(a, string(runtime), m))
	}
	return out
}
