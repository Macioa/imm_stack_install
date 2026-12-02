// Package settings ports utils/settings: a key/value store in the tool home.
//
// The TS tool encrypts ~/.immutable with a key derived from its own JS bundle hashes; that key
// cannot exist here, so the port keeps its own file, readable only by the user.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/home"
)

func Read() map[string]string {
	out := map[string]string{}
	raw, err := os.ReadFile(home.Settings())
	if err != nil {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func Get(key string) string { return Read()[key] }

// Has tells an unset key from an empty value, like getSetting returning undefined.
func Has(key string) bool { _, ok := Read()[key]; return ok }

func Update(values map[string]string) error {
	merged := Read()
	for k, v := range values {
		merged[k] = v
	}
	return write(merged)
}

func Clear() error { return os.Remove(home.Settings()) }

func write(values map[string]string) error {
	_ = os.MkdirAll(filepath.Dir(home.Settings()), 0o755)
	raw, _ := json.MarshalIndent(values, "", "  ")
	return os.WriteFile(home.Settings(), raw, 0o600)
}
