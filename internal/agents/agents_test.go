package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestFromDir(t *testing.T) {
	root := t.TempDir()
	claude, cursor, other := filepath.Join(root, "tools"), filepath.Join(root, "Cursor"), filepath.Join(root, "other")
	for _, d := range []string{claude, cursor, other} {
		_ = os.MkdirAll(d, 0o755)
	}
	_ = os.WriteFile(filepath.Join(claude, exe("claude")), nil, 0o755)
	if a, ok := FromDir(`"` + claude + `"`); !ok || a.ID != "claude" || a.CLI == "" {
		t.Errorf("claude dir: %+v %v", a, ok)
	}
	if a, ok := FromDir(cursor); !ok || a.ID != "cursor" {
		t.Errorf("cursor dir: %+v %v", a, ok)
	}
	if _, ok := FromDir(other); ok {
		t.Error("other dir should not be an agent")
	}
	if _, ok := FromDir(filepath.Join(root, "missing")); ok {
		t.Error("missing dir should not be an agent")
	}
}

func TestMergeServerKeepsOtherKeys(t *testing.T) {
	file := filepath.Join(t.TempDir(), "mcp.json")
	_ = os.WriteFile(file, []byte(`{"theme":"dark","mcpServers":{"other":{"command":"x"}}}`), 0o644)
	if err := mergeServer(file, "immutable", map[string]any{"command": "imm", "args": []string{"-mcp"}}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	doc := map[string]any{}
	_ = json.Unmarshal(raw, &doc)
	servers := doc["mcpServers"].(map[string]any)
	if doc["theme"] != "dark" || servers["other"] == nil || servers["immutable"] == nil {
		t.Errorf("merged badly: %s", raw)
	}
	if err := os.WriteFile(file, []byte("{bad"), 0o644); err != nil || mergeServer(file, "immutable", nil) == nil {
		t.Error("invalid JSON must not be overwritten")
	}
}
