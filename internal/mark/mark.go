// Package mark ports utils/mark.ts (mark) and compute_header (utils/gen_header.ts).
package mark

import (
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
)

var comments = map[string]string{"EX": "#", "JS": "//", "TS": "//"}

// Mark wraps str in IMMUTABLE tags with a random id, like mark({str, type, entity}, lang).
func Mark(str, entity, kind, lang string) string {
	tag := comments[lang] + " ** IMMUTABLE " + entity + " " + kind + " " + uuid() + " **"
	return strings.Join([]string{"", tag, str, tag, ""}, "\n")
}

func uuid() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

var (
	doSplit = fsgen.MustRe(`[ \n]+do(?=[\s:]|$)`, "")
	defRe   = fsgen.MustRe(`(defp{0,1})(.*)`, "s")
	trailRe = fsgen.MustRe(`,{0,1}\s*(do){0,1}$`, "")
)

// Header ports compute_header: the def head before " do", without def/defp.
func Header(definition string) string {
	first := definition
	if m, _ := doSplit.FindStringMatch(definition); m != nil {
		first = definition[:byteIndex(definition, m.Index)]
	}
	header := ""
	if m, _ := defRe.FindStringMatch(first); m != nil {
		header = m.GroupByNumber(2).String()
	}
	return strings.TrimSpace(fsgen.JSReplace(trailRe, "", header, ""))
}

func byteIndex(s string, runeIdx int) int {
	i := 0
	for b := range s {
		if i == runeIdx {
			return b
		}
		i++
	}
	return len(s)
}
