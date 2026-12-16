// Package agents is the -install step that sets up coding agents: it finds Claude Code and
// Cursor, installs graphify and its skill for each, registers this binary's MCP server (-mcp)
// with each, checks the bundled AgentSync and saves the found agents as the "agents" setting.
// When neither agent is found it asks (terminal and a pop up on the progress page) for the
// folder one is installed in. Every step is soft: a failure is reported, never fatal.
package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/progress"
	"github.com/Macioa/imm_stack_install/internal/settings"
)

// Agent is one found agent and the CLI (if any) it was found by.
type Agent struct {
	ID  string // agentsync and graphify id: "claude" or "cursor"
	CLI string // path to its CLI, "" when only its config dir was found
}

func userHome() string { h, _ := os.UserHomeDir(); return h }

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func look(names ...string) string {
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

func firstExisting(paths ...string) string {
	for _, p := range paths {
		if p != "" && exists(p) {
			return p
		}
	}
	return ""
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func findClaude() (Agent, bool) {
	cli := firstExisting(look("claude"), filepath.Join(userHome(), ".local", "bin", exe("claude")))
	return Agent{"claude", cli}, cli != "" || exists(filepath.Join(userHome(), ".claude"))
}

func findCursor() (Agent, bool) {
	local := os.Getenv("LOCALAPPDATA")
	cli := firstExisting(look("cursor"), filepath.Join(local, "Programs", "cursor", "resources", "app", "bin", "cursor.cmd"))
	app := firstExisting(filepath.Join(local, "Programs", "cursor"), "/Applications/Cursor.app", filepath.Join(userHome(), ".cursor"))
	return Agent{"cursor", cli}, cli != "" || app != ""
}

// Detect lists the agents installed on this machine.
func Detect() []Agent {
	found := []Agent{}
	for _, f := range []func() (Agent, bool){findClaude, findCursor} {
		if a, ok := f(); ok {
			found = append(found, a)
		}
	}
	return found
}

// FromDir names the agent installed in dir (a folder the user gave), by what it holds.
func FromDir(dir string) (Agent, bool) {
	dir = strings.Trim(strings.TrimSpace(dir), `"'`)
	lower := strings.ToLower(dir)
	claude := firstExisting(filepath.Join(dir, exe("claude")), filepath.Join(dir, "bin", exe("claude")))
	cursor := firstExisting(filepath.Join(dir, "resources", "app", "bin", "cursor.cmd"), filepath.Join(dir, "bin", "cursor"))
	switch {
	case dir == "" || !exists(dir):
		return Agent{}, false
	case claude != "":
		return Agent{"claude", claude}, true
	case cursor != "" || strings.Contains(lower, "cursor"):
		return Agent{"cursor", cursor}, true
	case strings.Contains(lower, "claude"):
		return Agent{"claude", ""}, true
	}
	return Agent{}, false
}

const askText = "No Claude Code or Cursor found. Folder Claude Code or Cursor is installed in (blank to skip):"

// ask keeps asking until the folder holds an agent or the user skips.
func ask() []Agent {
	for {
		dir := progress.Ask("agents_dir", askText)
		if strings.TrimSpace(dir) == "" {
			return nil
		}
		if a, ok := FromDir(dir); ok {
			return []Agent{a}
		}
		fmt.Println("  no Claude Code or Cursor in " + dir)
	}
}

// Setup runs every agent step and saves the agents it set up.
func Setup() {
	found := Detect()
	if len(found) == 0 {
		found = ask()
	}
	if len(found) == 0 {
		fmt.Println("  no coding agent set up (run imm_stack_install -install -agents to retry)")
		return
	}
	ids := []string{}
	for _, a := range found {
		ids = append(ids, a.ID)
	}
	soft("  agentsync (bundled)", checkAgentsync)
	soft("  graphify", installGraphify)
	for _, a := range found {
		soft("  graphify skill for "+a.ID, func() error { return run("graphify", "install", "--platform", a.ID) })
		soft("  immutable MCP server for "+a.ID, func() error { return registerMCP(a) })
	}
	_ = settings.Update(map[string]string{"agents": strings.Join(ids, ",")})
}

func soft(label string, fn func() error) {
	if err := progress.Step(label, fn); err != nil {
		fmt.Println("  note: " + strings.TrimSpace(label) + " failed: " + err.Error())
	}
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Env = home.Env()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %v %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func checkAgentsync() error {
	bin := filepath.Join(home.Toolchain(), "agentsync", "node_modules", ".bin")
	found := firstExisting(filepath.Join(bin, "agentsync.cmd"), filepath.Join(bin, "agentsync"))
	if found == "" {
		return fmt.Errorf("not in the bundle at %s", bin)
	}
	return run(found, "--version")
}

// installGraphify mirrors init_graphify: uv, then pipx, then pip --user.
func installGraphify() error {
	if look("graphify") != "" {
		return nil
	}
	tries := [][]string{{"uv", "tool", "install", "graphifyy"}, {"pipx", "install", "graphifyy"}, {"pip", "install", "--user", "graphifyy"}}
	errs := []string{}
	for _, t := range tries {
		if look(t[0]) == "" {
			continue
		}
		err := run(t[0], t[1:]...)
		if err == nil {
			return nil
		}
		errs = append(errs, err.Error())
	}
	return fmt.Errorf("install uv, pipx or pip first: %s", strings.Join(errs, "; "))
}

func self() string { p, _ := os.Executable(); return p }

func server() map[string]any {
	return map[string]any{"type": "stdio", "command": self(), "args": []string{"-mcp"}}
}

// registerMCP adds the "immutable" server at user scope: the claude CLI when found, else the
// agent's config JSON (~/.claude.json, ~/.cursor/mcp.json).
func registerMCP(a Agent) error {
	if a.ID == "claude" && a.CLI != "" {
		_ = run(a.CLI, "mcp", "remove", "--scope", "user", "immutable")
		raw, _ := json.Marshal(server())
		return run(a.CLI, "mcp", "add-json", "--scope", "user", "immutable", string(raw))
	}
	file := filepath.Join(userHome(), ".claude.json")
	if a.ID == "cursor" {
		file = filepath.Join(userHome(), ".cursor", "mcp.json")
	}
	return mergeServer(file, "immutable", server())
}

// mergeServer sets mcpServers[name] in a JSON config, keeping every other key.
func mergeServer(file, name string, srv map[string]any) error {
	doc := map[string]any{}
	if raw, err := os.ReadFile(file); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &doc); err != nil {
			return fmt.Errorf("%s is not valid JSON: %v", file, err)
		}
	}
	servers, _ := doc["mcpServers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	servers[name] = srv
	doc["mcpServers"] = servers
	out, _ := json.MarshalIndent(doc, "", "  ")
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	return os.WriteFile(file, append(out, '\n'), 0o644)
}
