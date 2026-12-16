// Package textutil ports small text helpers of ImmutableStack's utils: brackets.ts and comma_list.ts.
package textutil

import "strings"

// ClosingBracket ports closingBracket: the index of the "]" that closes the "[" at open, counting
// nested brackets, or -1 when it is never closed.
func ClosingBracket(text string, open int) int {
	depth := 0
	for i := open; i < len(text); i++ {
		switch text[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// CommaList ports commaList: the trimmed, non-empty items of a comma-separated list.
func CommaList(text string) []string {
	out := []string{}
	for _, item := range strings.Split(text, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}
