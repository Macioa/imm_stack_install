// Package fsgen ports generators/index.ts, injectors/index.ts and utils/format.ts.
//
// Every command formats once at the end (Flush); injectors that match formatted code
// pass FormatFirst, which formats only that file before matching.
package fsgen

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/dlclark/regexp2"

	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/run"
)

var (
	mu      sync.Mutex
	pending = map[string]bool{}
	// Umbrella is the dir mix format runs from; set by the command.
	Umbrella string
)

// Generate writes content to dir/filename, replacing any existing file.
func Generate(dir, filename, content, caller string) (string, error) {
	file := filepath.Join(dir, filename)
	history.File(file, caller)
	logx.Log(5, "TAN", caller)
	logx.Log(5, "", "Generating "+filename+" ...")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("error in %s: %w", caller, err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("error in %s: %w", caller, err)
	}
	queue(file)
	return file, nil
}

type Kind int

const (
	Before Kind = iota
	After
	Replace
)

// Injection mirrors [InjectType, RegExp, string | fn]. Pattern uses JS syntax, Flags like "gm".
type Injection struct {
	Kind    Kind
	Pattern string
	Flags   string
	Content string
	Fn      func(string) string
}

type InjectOpts struct {
	FormatFirst bool
	Caller      string
}

// Inject applies injections in order and fails when a pattern is not found.
func Inject(file string, injections []Injection, o InjectOpts) (string, error) {
	if o.FormatFirst && isPending(file) {
		if err := FormatNow([]string{file}); err != nil {
			return "", err
		}
	}
	history.File(file, o.Caller)
	logx.Log(5, "TAN", o.Caller)
	logx.Log(5, "", "Injecting into "+file+" ...")
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("error in %s: %w", o.Caller, err)
	}
	content := string(raw)
	for _, inj := range injections {
		next, err := apply(content, inj)
		if err != nil {
			return "", fmt.Errorf("%s: %w in %s", o.Caller, err, file)
		}
		content = next
	}
	if content == "" {
		return "", fmt.Errorf("insertion failed for %s", file)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		return "", err
	}
	queue(file)
	return file, nil
}

func apply(content string, inj Injection) (string, error) {
	if inj.Kind == Replace && inj.Fn != nil {
		return inj.Fn(content), nil
	}
	re, err := Re(inj.Pattern, inj.Flags)
	if err != nil {
		return "", err
	}
	switch inj.Kind {
	case Replace:
		replaced := JSReplace(re, inj.Flags, content, inj.Content)
		if inj.Content != "" && (replaced == content || replaced == "") {
			return "", fmt.Errorf("/%s/%s not found", inj.Pattern, inj.Flags)
		}
		return replaced, nil
	default:
		m, _ := re.FindStringMatch(content)
		if m == nil {
			return "", fmt.Errorf("/%s/%s not found", inj.Pattern, inj.Flags)
		}
		idx := runeToByte(content, m.Index)
		if inj.Kind == After {
			idx = runeToByte(content, m.Index+m.Length)
		}
		return content[:idx] + inj.Content + content[idx:], nil
	}
}

// Re compiles a JS regex with its flags (g is handled by JSReplace).
func Re(pattern, flags string) (*regexp2.Regexp, error) {
	opts := regexp2.RegexOptions(regexp2.ECMAScript)
	if strings.Contains(flags, "m") {
		opts |= regexp2.Multiline
	}
	if strings.Contains(flags, "i") {
		opts |= regexp2.IgnoreCase
	}
	if strings.Contains(flags, "s") {
		opts = (opts &^ regexp2.ECMAScript) | regexp2.Singleline
	}
	return regexp2.Compile(pattern, opts)
}

// MustRe panics on a bad pattern; patterns are constants in the port.
func MustRe(pattern, flags string) *regexp2.Regexp {
	re, err := Re(pattern, flags)
	if err != nil {
		panic(err)
	}
	return re
}

// JSReplace follows String.prototype.replace: first match only unless the g flag is set.
func JSReplace(re *regexp2.Regexp, flags, input, repl string) string {
	count := 1
	if strings.Contains(flags, "g") {
		count = -1
	}
	out, err := re.Replace(input, repl, -1, count)
	if err != nil {
		return input
	}
	return out
}

// Test reports whether a JS pattern matches.
func Test(pattern, flags, input string) bool {
	ok, _ := MustRe(pattern, flags).MatchString(input)
	return ok
}

// regexp2 reports rune offsets.
func runeToByte(s string, runeIdx int) int {
	i := 0
	for b := range s {
		if i == runeIdx {
			return b
		}
		i++
	}
	return len(s)
}

func queue(file string) {
	mu.Lock()
	defer mu.Unlock()
	pending[file] = true
}

func isPending(file string) bool {
	mu.Lock()
	defer mu.Unlock()
	return pending[file]
}

// Flush formats every queued file in one pass per language.
func Flush() error {
	mu.Lock()
	files := make([]string, 0, len(pending))
	for f := range pending {
		files = append(files, f)
	}
	mu.Unlock()
	sort.Strings(files)
	return FormatNow(files)
}

// FormatNow formats Elixir with mix format and TypeScript with the project's oxfmt, in parallel.
func FormatNow(files []string) error {
	mu.Lock()
	for _, f := range files {
		delete(pending, f)
	}
	mu.Unlock()
	ex, ts := split(files)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	wg.Add(2)
	go func() { defer wg.Done(); errs[0] = settled(func() error { return formatElixir(ex) }) }()
	go func() { defer wg.Done(); errs[1] = settled(func() error { return formatTS(ts) }) }()
	wg.Wait()
	for _, e := range errs {
		if e != nil && !strings.Contains(e.Error(), "Unknown dependency") {
			logx.Log(2, "YELLOW", "Format skipped: "+e.Error())
		}
	}
	return nil
}

var settle func()

// WaitFor names background work that rebuilds node_modules while the command goes on (-add_auth's
// UI install): wait blocks until it is done. The project's formatters run from node_modules, so a
// format that fails meanwhile, or finds no oxfmt, waits for that work and runs once more. nil clears it.
func WaitFor(wait func()) {
	mu.Lock()
	defer mu.Unlock()
	settle = wait
}

func waiter() func() {
	mu.Lock()
	defer mu.Unlock()
	return settle
}

func settled(format func() error) error {
	err := format()
	wait := waiter()
	if err == nil || wait == nil || strings.Contains(err.Error(), "Unknown dependency") {
		return err
	}
	wait()
	return format()
}

func split(files []string) (ex, ts []string) {
	for _, f := range files {
		switch {
		case strings.HasSuffix(f, ".ex"), strings.HasSuffix(f, ".exs"):
			ex = append(ex, f)
		case strings.HasSuffix(f, ".ts"), strings.HasSuffix(f, ".tsx"):
			ts = append(ts, f)
		}
	}
	return
}

func formatElixir(files []string) error {
	if len(files) == 0 {
		return nil
	}
	dir := Umbrella
	if dir == "" {
		dir = filepath.Dir(files[0])
	}
	return batches(files, func(b string) error {
		_, err := run.Shell(dir, "mix format "+b, run.Opts{Quiet: true, Caller: "format"})
		return err
	})
}

func formatTS(files []string) error {
	if len(files) == 0 {
		return nil
	}
	dir := filepath.Dir(files[0])
	bin := localOxfmt(dir)
	if wait := waiter(); bin == "" && wait != nil {
		wait()
		bin = localOxfmt(dir)
	}
	if bin == "" {
		return nil
	}
	return batches(files, func(b string) error {
		_, err := run.Shell(dir, quote(bin)+" "+b, run.Opts{Quiet: true, Caller: "format"})
		return err
	})
}

func localOxfmt(dir string) string {
	name := "oxfmt"
	if runtime.GOOS == "windows" {
		name = "oxfmt.cmd"
	}
	for d := dir; ; d = filepath.Dir(d) {
		bin := filepath.Join(d, "node_modules", ".bin", name)
		if _, err := os.Stat(bin); err == nil {
			return filepath.ToSlash(bin)
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

const maxArgs = 6000

func batches(files []string, fn func(string) error) error {
	cur := ""
	for _, f := range files {
		q := quote(filepath.ToSlash(f))
		if cur != "" && len(cur)+len(q) > maxArgs {
			if err := fn(cur); err != nil {
				return err
			}
			cur = ""
		}
		cur = strings.TrimSpace(cur + " " + q)
	}
	if cur == "" {
		return nil
	}
	return fn(cur)
}

func quote(s string) string { return `"` + s + `"` }

// Track records and queues a file written outside Generate (e.g. copied from the cache).
func Track(file, caller string) {
	history.File(file, caller)
	queue(file)
}

// GenerateOnce writes the file only when it is not there yet, so a rerun keeps what the user changed.
// It returns "" when the file already exists.
func GenerateOnce(dir, filename, content, caller string) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, filename)); err == nil {
		return "", nil
	}
	return Generate(dir, filename, content, caller)
}

// InjectOnce applies the injections only once: a file that already holds marker is left as it is.
func InjectOnce(file, marker string, injections []Injection, o InjectOpts) (string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	if strings.Contains(string(raw), marker) {
		return file, nil
	}
	return Inject(file, injections, o)
}

// FormatPending formats those of files that are queued, in one pass: one mix format VM for all
// of them, where FormatFirst on each would start one per file.
func FormatPending(files []string) error {
	queued := []string{}
	for _, f := range files {
		if isPending(f) {
			queued = append(queued, f)
		}
	}
	if len(queued) == 0 {
		return nil
	}
	return FormatNow(queued)
}
