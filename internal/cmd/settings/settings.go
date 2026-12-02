// Package settings ports commands/immutable_settings.ts.
package settings

import (
	"encoding/json"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/logx"
	store "github.com/Macioa/imm_stack_install/internal/settings"
)

func Run(args []string) error {
	switch {
	case len(args) > 0 && args[0] == "-clear":
		_ = store.Clear()
		logx.Log(1, "GREEN", "Settings cleared")
	case len(args) > 0 && args[0] == "-print":
		logx.Log(1, "GREEN", "Found settings.", pretty(store.Read()))
	case len(args) > 0 && args[0] == "-get":
		found := map[string]string{}
		for _, k := range args[1:] {
			found[k] = store.Get(k)
		}
		logx.Log(1, "GREEN", "Found settings.", pretty(found))
	default:
		if err := store.Update(pairs(args)); err != nil {
			return err
		}
		logx.Log(1, "GREEN", "Settings updated", pretty(store.Read()))
	}
	return nil
}

// pairs reads "key: value, key2: value2" as alternating args, trimming a trailing : or ,.
func pairs(args []string) map[string]string {
	out := map[string]string{}
	for i := 0; i+1 < len(args); i += 2 {
		out[trim(args[i])] = trim(args[i+1])
	}
	if len(args)%2 == 1 {
		out[trim(args[len(args)-1])] = ""
	}
	return out
}

func trim(s string) string { return strings.TrimRight(s, ":,") }

func pretty(v any) string {
	raw, _ := json.MarshalIndent(v, "", "  ")
	return string(raw)
}
