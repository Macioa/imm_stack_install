// Package mcp ports ImmutableStack's mcp/ (stdio MCP server): one tool per command, plus git, listed from
// tools.json (copied verbatim from mcp/tools.json). A call runs this binary in the tool's cwd,
// streams each output line as a progress notification when the client asks for progress, and
// returns the exit code and the output's tail. -install registers it with Claude Code and Cursor.
package mcp

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
)

//go:embed tools.json
var toolsJSON []byte

type tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type request struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

var (
	outMu sync.Mutex
	ansi  = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
)

// toolsWithoutTemplate ports toolsWithoutTemplate: template is for people, not part of the MCP tool shape.
func toolsWithoutTemplate() []tool {
	var doc struct{ Tools []tool }
	_ = json.Unmarshal(toolsJSON, &doc)
	return doc.Tools
}

func send(w io.Writer, v any) {
	b, _ := json.Marshal(v)
	outMu.Lock()
	defer outMu.Unlock()
	fmt.Fprintf(w, "%s\n", b)
}

func reply(w io.Writer, id json.RawMessage, result any) {
	send(w, map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func textResult(text string, isError bool) map[string]any {
	return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": isError}
}

// Run serves MCP over stdin/stdout until stdin closes.
func Run(_ []string) error { return Serve(os.Stdin, os.Stdout) }

func Serve(in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	wg := sync.WaitGroup{}
	for sc.Scan() {
		var req request
		if json.Unmarshal(sc.Bytes(), &req) != nil {
			continue
		}
		wg.Add(1)
		go func() { defer wg.Done(); handle(out, req) }()
	}
	wg.Wait()
	return sc.Err()
}

func handle(out io.Writer, req request) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		reply(out, req.ID, map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "immutable", "version": "0.1.0"},
		})
	case "tools/list":
		reply(out, req.ID, map[string]any{"tools": toolsWithoutTemplate()})
	case "tools/call":
		reply(out, req.ID, call(out, req.Params))
	case "ping":
		reply(out, req.ID, map[string]any{})
	default:
		if len(req.ID) > 0 {
			send(out, map[string]any{"jsonrpc": "2.0", "id": req.ID,
				"error": map[string]any{"code": -32601, "message": "Method not found: " + req.Method}})
		}
	}
}

func call(out io.Writer, raw json.RawMessage) map[string]any {
	var p struct {
		Name      string `json:"name"`
		Arguments Input  `json:"arguments"`
		Meta      struct {
			ProgressToken any `json:"progressToken"`
		} `json:"_meta"`
	}
	_ = json.Unmarshal(raw, &p)
	argv, cwd := ToArgv(p.Name, p.Arguments), str(p.Arguments["cwd"])
	onLine := progress(out, p.Meta.ProgressToken)
	switch {
	case p.Name == "git":
		return gitTool(p.Arguments, onLine)
	case argv == nil:
		return textResult("Unknown tool: "+p.Name, true)
	case p.Name != "settings" && cwd == "":
		return textResult(p.Name+" needs cwd", true)
	}
	code, tail := runBin(bin(), argv, cwd, onLine)
	return textResult(fmt.Sprintf("$ immutable %s\nexit code: %d\n\n%s", strings.Join(argv, " "), code, tail), code != 0)
}

// progress sends one progress notification per output line, when the client sent a progress token.
func progress(out io.Writer, token any) func(string) {
	count := 0
	return func(line string) {
		if token == nil {
			return
		}
		count++
		send(out, map[string]any{"jsonrpc": "2.0", "method": "notifications/progress",
			"params": map[string]any{"progressToken": token, "progress": count, "message": line}})
	}
}

// bin is IMMUTABLE_BIN, else this binary.
func bin() string {
	if b := os.Getenv("IMMUTABLE_BIN"); b != "" {
		return b
	}
	exe, _ := os.Executable()
	return exe
}

// runBin ports runImmutable: runs exe in cwd, hands each output line to onLine and returns the
// exit code and the last 200 lines.
func runBin(exe string, argv []string, cwd string, onLine func(string)) (int, string) {
	cmd := exec.Command(exe, argv...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "IMM_STACK_NO_BROWSER=1")
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	lines, done := []string{}, make(chan struct{})
	go func() {
		sc := bufio.NewScanner(pr)
		for sc.Scan() {
			l := strings.TrimRight(ansi.ReplaceAllString(sc.Text(), ""), "\r")
			if strings.TrimSpace(l) == "" {
				continue
			}
			lines = append(lines, l)
			onLine(l)
		}
		close(done)
	}()
	err := cmd.Run()
	pw.Close()
	<-done
	if len(lines) > 200 {
		lines = lines[len(lines)-200:]
	}
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		lines, code = append(lines, exe+": "+err.Error()), 127
	}
	return code, strings.Join(lines, "\n")
}
