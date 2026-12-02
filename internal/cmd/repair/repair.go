// Package repair ports commands/immutable_repair.ts, repair/index.ts, repair/types/full.ts and
// repair/adapters/openai.ts: send IMMUTABLE-marked sections of a file to an LLM and write back the fix.
//
//	imm_stack_install -repair <file> [entity] [-p prompt] [-t TARGET...] [-c entity...] [-f TARGET...] [-o option...]
package repair

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dlclark/regexp2"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/settings"
)

type args struct {
	file, entity, prompt                      string
	targets, context, contextTargets, options []string
}

var aliases = map[string]string{"-p": "prompt", "--prompt": "prompt", "-t": "targets", "--targets": "targets", "-c": "context", "--context": "context", "-f": "contexttargets", "--contexttargets": "contexttargets", "-o": "options", "--options": "options"}

// parse mirrors the yargs setup: <file> [entity], array options take values until the next flag.
func parse(argv []string) (args, error) {
	a := args{}
	pos := []string{}
	current := ""
	for _, v := range argv {
		if name, ok := aliases[v]; ok {
			current = name
			continue
		}
		switch current {
		case "prompt":
			a.prompt, current = v, ""
		case "targets":
			a.targets = append(a.targets, v)
		case "context":
			a.context = append(a.context, v)
		case "contexttargets":
			a.contextTargets = append(a.contextTargets, v)
		case "options":
			a.options = append(a.options, v)
		default:
			if strings.HasPrefix(v, "-") {
				return a, fmt.Errorf("unknown argument: %s", v)
			}
			pos = append(pos, v)
		}
	}
	if len(pos) == 0 {
		return a, fmt.Errorf("usage: imm_stack_install -repair <file> [entity] [-p prompt] [-t TARGETS] [-c ENTITIES] [-f CONTEXT_TARGETS]")
	}
	full, _ := filepath.Abs(pos[0])
	if _, err := os.Stat(full); err != nil {
		return a, fmt.Errorf("file not found: %s", full)
	}
	a.file = full
	if len(pos) > 1 {
		a.entity = pos[1]
	}
	return a, nil
}

// routes ports TARGET_ROUTES (relative to the umbrella dir).
func routes(app appdata.AppData, entity string) [][2]string {
	n := names.FromSingularSnake(entity)
	s, uc, ss := app.AppNameSnake, n.SingleUpperCamel, n.SingleSnake
	state := "apps/" + s + "/lib/typescript/state/" + uc + ".tsx"
	stateTest := "apps/" + s + "/lib/typescript/state/" + uc + ".test.tsx"
	return [][2]string{
		{"APPSTATE", state}, {"INITIAL_APPSTATE", state}, {"GENERIC_APPSTATE", state},
		{"REDUCER", state}, {"REDUCER_TEST", stateTest}, {"SELECTOR", state}, {"SELECTOR_TEST", stateTest},
		{"TYPEDEF", state}, {"FACTORY", state},
		{"REQUEST_API", "apps/" + s + "/lib/typescript/requests/" + uc + ".tsx"},
		{"API_RESPONSE", "apps/" + s + "/lib/typescript/requests/" + uc + "Response.tsx"},
		{"SCHEMA", "apps/" + s + "/lib/" + s + "/" + ss + ".ex"},
		{"CONTEXT", "apps/" + s + "/lib/" + ss + "_context.ex"},
		{"CONTEXT_TEST", "apps/" + s + "/test/" + ss + "_context_test.exs"},
		{"CONTROLLER", "apps/" + s + "_web/lib/" + s + "_web/controllers/" + ss + "_controller.ex"},
		{"JSON_HANDLER", "apps/" + s + "_web/lib/" + s + "_web/controllers/" + ss + "_json.ex"},
		{"FALLBACK_CONTROLLER", "apps/" + s + "_web/lib/" + s + "/controllers/fallback_controller.ex"},
		{"ROUTER", "apps/" + s + "_web/lib/" + s + "_web/router.ex"},
	}
}

func route(app appdata.AppData, entity, target string) string {
	for _, r := range routes(app, entity) {
		if r[0] == target {
			return r[1]
		}
	}
	return ""
}

// marked ports marked({type}): the text between a pair of IMMUTABLE <entity> <type> <id> tags.
func marked(kind string) func(string) string {
	group := func(v string) string { return "(" + strings.ReplaceAll(v, "(", "(?:") + ")" }
	e, t := group(`\w*`), group(regexp.QuoteMeta(kind))
	id := `([a-z\d\-]{36})`
	prefix := `[\s\/]{3}\*\*\sIMMUTABLE\s` + e + `\s` + t + `\s` + id + `\s\*\*\n`
	suffix := `[\s\/]{3}\*\*\s+IMMUTABLE\s` + e + `\s` + t + `\s\3\s\*\*`
	re := fsgen.MustRe(`(?<=`+prefix+`)(.*)(?=`+suffix+`)`, "gsm")
	return func(s string) string {
		m, _ := re.FindStringMatch(s)
		if m == nil {
			return ""
		}
		return m.String()
	}
}

type contextItem struct {
	Name string `json:"name"`
	Body string `json:"body"`
	Desc string `json:"desc"`
}

func readUmbrella(app appdata.AppData, rel string) string {
	raw, _ := os.ReadFile(filepath.Join(app.UmbrellaDir, rel))
	return string(raw)
}

func contexts(app appdata.AppData, a args) []contextItem {
	out := []contextItem{}
	for _, entity := range a.context {
		if len(a.contextTargets) == 0 {
			r := routes(app, entity)[0][1]
			body, _ := json.Marshal([]string{readUmbrella(app, r)})
			out = append(out, contextItem{entity, string(body), entity + " State Context"})
			continue
		}
		for _, t := range a.contextTargets {
			section := marked(t)(readUmbrella(app, route(app, entity, t)))
			body, _ := json.Marshal([]string{section})
			out = append(out, contextItem{entity + " " + t, string(body), entity + " " + t + " Context"})
		}
	}
	return out
}

var output = []string{
	"Return the full contents of the file with changes made",
	"do not alter any code except in targets",
	"minimal changes for working code",
}

func Run(argv []string) error {
	a, err := parse(argv)
	if err != nil {
		return err
	}
	if settings.Get("llm") != "openai" {
		logx.Log(1, "RED", "llm not selected or no adapter found for the selected llm", "imm_stack_install -settings llm: openai openai: MY-OPENAI-KEY")
		return nil
	}
	cwd, _ := os.Getwd()
	app, _ := appdata.Read(cwd)
	raw, err := os.ReadFile(a.file)
	if err != nil {
		return err
	}
	content := string(raw)
	targets := []string{content}
	if len(a.targets) > 0 {
		targets = []string{}
		for _, t := range a.targets {
			targets = append(targets, marked(t)(content))
		}
	}
	prompt := a.prompt
	if prompt == "" {
		prompt = "Fix the target code in this file."
	}
	ctx := contexts(app, a)
	updated := content
	for _, t := range targets {
		result, err := query(prompt, t, ctx)
		if err != nil {
			return err
		}
		if result != "" && t != "" {
			updated = strings.Replace(updated, t, result, 1)
		}
	}
	if err := os.WriteFile(a.file, []byte(updated), 0o644); err != nil {
		return err
	}
	logx.Log(4, "GREEN", "Repair complete")
	logx.Log(4, "BLUE", "           in "+a.file)
	diff := exec.Command("git", "--paginate", "diff", a.file)
	diff.Stdout, diff.Stderr, diff.Stdin = os.Stdout, os.Stderr, os.Stdin
	_ = diff.Run()
	logx.Log(4, "GREEN", "Revert changes with")
	logx.Log(4, "BLUE", "           git checkout -- "+a.file)
	return nil
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	Name    string `json:"name"`
}

func jsonOf(v any) string { b, _ := json.Marshal(v); return string(b) }

var fenceStart = regexp2.MustCompile("^```typescript", regexp2.ECMAScript)
var fenceEnd = regexp2.MustCompile("```$", regexp2.ECMAScript)

// query ports the openai adapter.
func query(prompt, target string, ctx []contextItem) (string, error) {
	msgs := []message{
		{"user", jsonOf(map[string]string{"prompt": prompt}), "prompt"},
		{"user", jsonOf(map[string]string{"target": target}), "target"},
	}
	for _, c := range ctx {
		msgs = append(msgs, message{"assistant", jsonOf(c), "associated_type_declarations$"})
	}
	for i, rule := range output {
		msgs = append(msgs, message{"system", jsonOf(map[string]string{"rule": rule}), fmt.Sprintf("output_rule_%d", i)})
	}
	body, _ := json.Marshal(map[string]any{"messages": msgs, "model": "gpt-3.5-turbo", "temperature": 0.2})
	req, _ := http.NewRequest("POST", "https://api.openai.com/v1/chat/completions", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+settings.Get("openai"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("no repair returned (HTTP %s)", resp.Status)
	}
	out, _ := fenceStart.Replace(parsed.Choices[0].Message.Content, "", -1, -1)
	out, _ = fenceEnd.Replace(out, "", -1, -1)
	return out, nil
}
