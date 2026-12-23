package injshared

import (
	"strings"

	"github.com/dlclark/regexp2"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

// Ports injectors/shared/elixir_list.ts: adds an entry to an Elixir list literal, once. The list is
// found by a regex with three groups (opening, items, closing); an entry is skipped when the list
// already names it as a whole name, so :my_app_bill is not taken for :my_app_billing. Logs when
// the list is missing instead of skipping silently.

// Edit mirrors the TS Edit type.
type Edit = func(content string) string

func warnMissing(file, entry string) {
	logx.Log(1, "RED", "\nCould not find where to add \""+entry+"\" in "+file+": add it by hand.\n")
}

// appended: the list's text with the entry at its end, whether the formatter left a trailing comma or not.
func appended(items, entry string) string {
	parts := []string{}
	for _, p := range []string{strings.TrimSuffix(strings.TrimSpace(items), ","), entry} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ", ")
}

func isListed(items, name string) bool {
	return fsgen.Test(`(?<![\w.])`+strings.ReplaceAll(name, ".", `\.`)+`(?![\w.])`, "", items)
}

// WithListEntry ports with_list_entry. list is a JS regex (fsgen.MustRe) with three groups.
func WithListEntry(file string, list *regexp2.Regexp, name, entry string) Edit {
	return func(content string) string {
		found, _ := list.FindStringMatch(content)
		switch {
		case found == nil:
			warnMissing(file, entry)
			return content
		case isListed(found.GroupByNumber(2).String(), name):
			return content
		}
		out, err := list.ReplaceFunc(content, func(m regexp2.Match) string {
			return m.GroupByNumber(1).String() + appended(m.GroupByNumber(2).String(), entry) + m.GroupByNumber(3).String()
		}, -1, 1)
		if err != nil {
			return content
		}
		return out
	}
}

// ApplyEdits ports apply_edits: applies edits in order to a file's text.
func ApplyEdits(edits []Edit) Edit {
	return func(content string) string {
		for _, edit := range edits {
			content = edit(content)
		}
		return content
	}
}
