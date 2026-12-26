package mcp

import (
	"fmt"
	"strings"
)

// Ports mcp/args.ts: an MCP tool call becomes the command line, the command flag then its
// positional args and flags. A release takes env, then components (empty when only a platform is
// given), then platform.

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

func argIfSet(v any) []string {
	if s := str(v); s != "" {
		return []string{s}
	}
	return nil
}

func flagIfTrue(v any, name string) []string {
	if b, _ := v.(bool); b {
		return []string{name}
	}
	return nil
}

func flagWithValueIfSet(v any, name string) []string {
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
	return settingsKeyValueArgs(in["values"])
}

// settingsKeyValueArgs: key: value pairs as -settings takes them, "key:" "value".
func settingsKeyValueArgs(v any) []string {
	values, _ := v.(map[string]any)
	out := []string{}
	for k, v := range values {
		out = append(out, k+":", str(v))
	}
	return out
}

func releaseArgs(in Input) []string {
	names := strings.Join(list(in["components"]), ",")
	positionals := argIfSet(names)
	if str(in["platform"]) != "" {
		positionals = []string{names, str(in["platform"])}
	}
	return cat([]string{str(in["env"])}, positionals, flagWithValueIfSet(in["cloud"], "-cloud"),
		flagIfTrue(in["public"], "-public"), flagIfTrue(in["force"], "-force"))
}

var argv = map[string]func(Input) []string{
	"init": func(in Input) []string {
		return cat([]string{"-init", str(in["project_name"])}, flagWithValueIfSet(strings.Join(list(in["agents"]), ","), "-agents"))
	},
	"genfile":    func(in Input) []string { return []string{"-genfile", str(in["name"])} },
	"gen":        func(in Input) []string { return []string{"-gen", str(in["genfile_path"])} },
	"genChannel": func(in Input) []string { return []string{"-gen_channel", str(in["channel_name"])} },
	"addApi":     func(in Input) []string { return cat([]string{"-add_api", str(in["api_name"])}, argIfSet(in["port"])) },
	"addGraphql": func(in Input) []string { return cat([]string{"-add_graphql"}, list(in["apis"]), argIfSet(in["port"])) },
	"addUi":      func(in Input) []string { return []string{"-add_ui", str(in["ui_name"])} },
	"addAuth":    func(in Input) []string { return cat([]string{"-add_auth"}, list(in["uis"]), argIfSet(in["port"])) },
	"addDb": func(in Input) []string {
		return cat([]string{"-add_db", str(in["name"])}, flagIfTrue(in["time_series"], "-time_series"), flagIfTrue(in["vector"], "-vector"))
	},
	"addMobile": func(in Input) []string { return cat([]string{"-add_mobile"}, argIfSet(in["name"])) },
	"addQueue": func(in Input) []string {
		t := queueTypes[str(in["type"])]
		if t == "" {
			t = "-queue"
		}
		return []string{"-add_queue", str(in["queue_name"]), t}
	},
	"addWorker": func(in Input) []string {
		return cat([]string{"-add_worker", str(in["worker_name"])}, flagWithValueIfSet(in["queue"], "-queue"),
			flagWithValueIfSet(in["process_on"], "-process_on"), flagWithValueIfSet(in["env"], "-env"))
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
