// Package history ports utils/history_cache.ts: a per-command log of commands and touched files.
package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type command struct {
	Command string `json:"command"`
	Dir     string `json:"dir"`
	Caller  string `json:"caller"`
}

var (
	mu       sync.Mutex
	umbrella string
	name     string
	commands []command
	files    = map[string]any{}
)

func SetUmbrella(dir string) {
	abs, _ := filepath.Abs(dir)
	umbrella = filepath.ToSlash(abs)
}

func Command(cmd, dir, caller string) {
	mu.Lock()
	defer mu.Unlock()
	commands = append(commands, command{cmd, dir, or(caller, "unreferenced")})
}

// File records that caller touched path, nested by folder like file_modifications.
func File(path, caller string) {
	mu.Lock()
	defer mu.Unlock()
	rel := strings.TrimPrefix(filepath.ToSlash(path), umbrella)
	parts := strings.FieldsFunc(rel, func(r rune) bool { return r == '/' })
	if len(parts) == 0 {
		return
	}
	node := files
	for _, p := range parts[:len(parts)-1] {
		next, ok := node[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			node[p] = next
		}
		node = next
	}
	last := parts[len(parts)-1]
	prev, _ := node[last].([]string)
	node[last] = append(prev, or(caller, "unreferenced"))
}

// Write saves .immutable_history_<logName>.json in the umbrella dir.
func Write(umbrellaDir, logName string) error {
	mu.Lock()
	defer mu.Unlock()
	name = logName
	data, _ := json.MarshalIndent(map[string]any{
		"_name":              name,
		"commands":           orEmpty(commands),
		"file_modifications": files,
	}, "", "  ")
	return os.WriteFile(filepath.Join(umbrellaDir, ".immutable_history_"+logName+".json"), data, 0o644)
}

func or(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func orEmpty(c []command) []command {
	if c == nil {
		return []command{}
	}
	return c
}
