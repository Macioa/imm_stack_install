package fsgen

// Generic helpers ported from generators/index.ts (generateFiles), injectors/index.ts (append_once),
// utils/edit_once.ts, utils/brackets.ts and utils/read_file.ts.

import (
	"fmt"
	"os"
	"strings"
	"unicode"

	"github.com/dlclark/regexp2"
)

// FileTable ports FileTable: one [dir, filename, content] row per file.
type FileTable [][3]string

// GenerateFiles ports generateFiles: writes every file of the table, logged under one caller.
func GenerateFiles(files FileTable, caller string) ([]string, error) {
	out := []string{}
	for _, f := range files {
		file, err := Generate(f[0], f[1], f[2], caller)
		if err != nil {
			return out, err
		}
		out = append(out, file)
	}
	return out, nil
}

// AppendOnce ports append_once: adds block after the file's trimmed text, unless it holds marker.
func AppendOnce(file, marker, block, caller string) (string, error) {
	return InjectOnce(file, marker, []Injection{{Kind: Replace, Fn: func(content string) string {
		return strings.TrimRightFunc(content, unicode.IsSpace) + "\n" + block
	}}}, InjectOpts{Caller: caller})
}

// JSReplaceFunc follows String.prototype.replace with a replacer function: first match only
// unless the g flag is set.
func JSReplaceFunc(re *regexp2.Regexp, flags, input string, fn func(match string) string) string {
	count := 1
	if strings.Contains(flags, "g") {
		count = -1
	}
	out, err := re.ReplaceFunc(input, func(m regexp2.Match) string { return fn(m.String()) }, -1, count)
	if err != nil {
		return input
	}
	return out
}

// EditOnce ports edit_once: skipped when marker is there already; an error when the JS anchor
// (with its flags) is missing, so a project that moved its code is reported instead of silently
// left unchanged. A file still queued for formatting is formatted first, so the anchor sees
// formatted code as it does in the TS tool.
func EditOnce(file, marker, anchor, flags string, replace func(string) string, caller string) ([]string, error) {
	if err := FormatPending([]string{file}); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", caller, err)
	}
	content := string(raw)
	if strings.Contains(content, marker) {
		return []string{}, nil
	}
	re := MustRe(anchor, flags)
	if ok, _ := re.MatchString(content); !ok {
		return nil, fmt.Errorf("%s: could not find /%s/%s in %s", caller, anchor, flags, file)
	}
	if err := os.WriteFile(file, []byte(JSReplaceFunc(re, flags, content, replace)), 0o644); err != nil {
		return nil, err
	}
	return []string{file}, nil
}

// EditOnceIfPresent ports edit_once_if_present: EditOnce when the file exists.
func EditOnceIfPresent(file, marker, anchor, flags string, replace func(string) string, caller string) ([]string, error) {
	if !exists(file) {
		return []string{}, nil
	}
	return EditOnce(file, marker, anchor, flags, replace, caller)
}

// EditOnceIfMatches ports edit_once_if_matches: EditOnce when the file exists and holds the anchor.
func EditOnceIfMatches(file, marker, anchor, flags string, replace func(string) string, caller string) ([]string, error) {
	if !exists(file) || !Test(anchor, flags, ReadIfExists(file)) {
		return []string{}, nil
	}
	return EditOnce(file, marker, anchor, flags, replace, caller)
}

// ClosingBracket ports closingBracket: the byte index of the ] closing the [ at byte index open,
// or -1 when it is never closed.
func ClosingBracket(text string, open int) int {
	depth := 0
	for i := open; i < len(text); i++ {
		switch text[i] {
		case '[':
			depth++
		case ']':
			depth--
		default:
			continue
		}
		if depth == 0 {
			return i
		}
	}
	return -1
}

// ReadIfExists ports readIfExists: the file's text, or "" when there is no such file.
func ReadIfExists(file string) string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	return string(raw)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
