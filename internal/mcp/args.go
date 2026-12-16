package mcp

import (
	"fmt"
	"strings"
)

// Ports mcp/args.ts: an MCP tool call becomes the command line, the command flag then its
// positional args and flags.

type Input map[string]any

func str(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return fmt.Sprint(int64(t))
		}
		return fmt.Sprint(t)
	default:
		return fmt.Sprint(t)
	}
}

func list(v any) []string {
	arr, _ := v.([]any)
	out := []string{}
	for _, x := range arr {
		if s := str(x); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func opt(v any) []string {
	if s := str(v); s != "" {
		return []string{s}
	}
	return nil
}

func flag(v any, name string) []string {
	if b, _ := v.(bool); b {
		return []string{name}
	}
	return nil
}

func valueFlag(v any, name string) []string {
	if s := str(v); s != "" {
		return []string{name, s}
	}
	return nil
}

var queueTypes = map[string]string{"queue": "-queue", "pubsub": "-pubsub", "logstream": "-logstream"}

func cat(parts ...[]string) []string {
	out := []string{}
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func settingsArgs(in Input) []string {
	switch str(in["action"]) {
	case "get":
		return []string{"-get", str(in["key"])}
	case "print":
		return []string{"-print"}
	case "clear":
		return []string{"-clear"}
	}
	values, _ := in["values"].(map[string]any)
	out := []string{}
	for k, v := range values {
		out = append(out, k+":", str(v))
	}
	return out
}

func releaseArgs(in Input) []string {
	names := strings.Join(list(in["components"]), ",")
	positionals := opt(names)
	if str(in["platform"]) != "" {
		positionals = []string{names, str(in["platform"])}
	}
	return cat([]string{str(in["env"])}, positionals, valueFlag(in["cloud"], "-cloud"))
}

var argv = map[string]func(Input) []string{
	"init": func(in Input) []string {
		return cat([]string{"-init", str(in["project_name"])}, valueFlag(strings.Join(list(in["agents"]), ","), "-agents"))
	},
	"genfile":    func(in Input) []string { return []string{"-genfile", str(in["name"])} },
	"gen":        func(in Input) []string { return []string{"-gen", str(in["genfile_path"])} },
	"genChannel": func(in Input) []string { return []string{"-gen_channel", str(in["channel_name"])} },
	"addApi":     func(in Input) []string { return cat([]string{"-add_api", str(in["api_name"])}, opt(in["port"])) },
	"addUi":      func(in Input) []string { return []string{"-add_ui", str(in["ui_name"])} },
	"addAuth":    func(in Input) []string { return cat([]string{"-add_auth"}, list(in["uis"]), opt(in["port"])) },
	"addDb": func(in Input) []string {
		return cat([]string{"-add_db", str(in["name"])}, flag(in["time_series"], "-time_series"), flag(in["vector"], "-vector"))
	},
	"addMobile": func(in Input) []string { return cat([]string{"-add_mobile"}, opt(in["name"])) },
	"addQueue": func(in Input) []string {
		t := queueTypes[str(in["type"])]
		if t == "" {
			t = "-queue"
		}
		return []string{"-add_queue", str(in["queue_name"]), t}
	},
	"addWorker": func(in Input) []string {
		return cat([]string{"-add_worker", str(in["worker_name"])}, valueFlag(in["queue"], "-queue"),
			valueFlag(in["process_on"], "-process_on"), valueFlag(in["env"], "-env"))
	},
	"addPayments": func(Input) []string { return []string{"-add_payments"} },
	"release":     func(in Input) []string { return cat([]string{"-release"}, releaseArgs(in)) },
	"settings":    func(in Input) []string { return cat([]string{"-settings"}, settingsArgs(in)) },
}

// ToArgv is the argv for a tool, or nil for a tool the MCP does not run.
func ToArgv(tool string, in Input) []string {
	if f, ok := argv[tool]; ok {
		return f(in)
	}
	return nil
}
