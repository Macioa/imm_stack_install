// Package tmpl renders TS template literals copied verbatim from ImmutableStack.
//
// Template text keeps its JS escapes exactly as in the TS source, so a TS diff applies to the
// .tmpl file directly. ${name} is filled from vars. An escaped \${ stays literal. Expressions
// that are not plain names are replaced by a named placeholder in the .tmpl file and computed
// in Go. A ${...} with no value is an error, which keeps the port from silently dropping text.
package tmpl

import (
	"fmt"
	"strconv"
	"strings"
)

type Vars map[string]string

// Render fills ${name} placeholders and applies JS template-literal escapes.
func Render(text string, vars Vars) (string, error) {
	// JS normalizes template literal line endings to LF, whatever the source checkout uses
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var b strings.Builder
	b.Grow(len(text))
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c == '\\' && i+3 < len(text) && text[i+1] == 'x':
			n, _ := strconv.ParseUint(text[i+2:i+4], 16, 8)
			b.WriteByte(byte(n))
			i += 3
		case c == '\\' && i+5 < len(text) && text[i+1] == 'u' && text[i+2] != '{':
			n, _ := strconv.ParseUint(text[i+2:i+6], 16, 32)
			b.WriteRune(rune(n))
			i += 5
		case c == '\\' && i+1 < len(text):
			i++
			b.WriteString(unescape(text[i]))
		case c == '$' && i+1 < len(text) && text[i+1] == '{':
			end := strings.IndexByte(text[i:], '}')
			if end < 0 {
				return "", fmt.Errorf("unclosed ${ at %d", i)
			}
			key := strings.TrimSpace(text[i+2 : i+end])
			v, ok := vars[key]
			if !ok {
				return "", fmt.Errorf("template value missing: ${%s}", key)
			}
			b.WriteString(v)
			i += end
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), nil
}

// Must renders or panics; templates are constants, so a miss is a porting bug.
func Must(text string, vars Vars) string {
	out, err := Render(text, vars)
	if err != nil {
		panic(err)
	}
	return out
}

func unescape(c byte) string {
	switch c {
	case 'n':
		return "\n"
	case 't':
		return "\t"
	case 'r':
		return "\r"
	case '0':
		return "\x00"
	default: // \\ \` \$ \' \" and unknown escapes keep the char, as in JS
		return string(c)
	}
}

// Merge combines var maps, later ones winning.
func Merge(maps ...Vars) Vars {
	out := Vars{}
	for _, m := range maps {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}
