// Command tmplx lists or extracts the template literals of a TS file, verbatim, for porting:
//
//	go run ./tools/tmplx <file.ts>                 # list literals with index, line and ${} keys
//	go run ./tools/tmplx <file.ts> <index> [out]   # print or write one literal's raw text
//	go run ./tools/tmplx <file.ts> -skeleton        # the code with long literals folded to <<T n>>
//
// Raw text keeps JS escapes; internal/tmpl renders it. Nested literals stay inside ${...}.
package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type literal struct {
	start, line int
	text        string
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: tmplx <file.ts> [index] [out]")
		os.Exit(1)
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	lits := Scan(string(raw))
	if len(os.Args) > 2 && os.Args[2] == "-skeleton" {
		fmt.Print(Skeleton(string(raw), lits))
		return
	}
	if len(os.Args) == 2 {
		for i, l := range lits {
			fmt.Printf("%3d  line %-5d %5d chars  %s\n", i, l.line, len(l.text), strings.Join(Keys(l.text), " "))
		}
		return
	}
	i, _ := strconv.Atoi(os.Args[2])
	if len(os.Args) > 3 {
		_ = os.WriteFile(os.Args[3], []byte(lits[i].text), 0o644)
		return
	}
	fmt.Print(lits[i].text)
}

// Scan finds top-level template literals, skipping strings, comments and regex-free code.
func Scan(src string) []literal {
	out := []literal{}
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '/':
			i = skipComment(src, i)
		case '\'', '"':
			i = skipString(src, i)
		case '`':
			end := templateEnd(src, i)
			out = append(out, literal{i, strings.Count(src[:i], "\n") + 1, src[i+1 : end]})
			i = end
		}
	}
	return out
}

func skipComment(src string, i int) int {
	if i+1 >= len(src) {
		return i
	}
	switch src[i+1] {
	case '/':
		if j := strings.IndexByte(src[i:], '\n'); j >= 0 {
			return i + j
		}
		return len(src)
	case '*':
		if j := strings.Index(src[i+2:], "*/"); j >= 0 {
			return i + 2 + j + 1
		}
		return len(src)
	}
	return i
}

func skipString(src string, i int) int {
	q := src[i]
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			j++
		case q, '\n':
			return j
		}
	}
	return len(src)
}

// templateEnd returns the index of the closing backtick, following ${ ... } nesting.
func templateEnd(src string, i int) int {
	for j := i + 1; j < len(src); j++ {
		switch {
		case src[j] == '\\':
			j++
		case src[j] == '`':
			return j
		case src[j] == '$' && j+1 < len(src) && src[j+1] == '{':
			j = exprEnd(src, j+2)
		}
	}
	return len(src)
}

func exprEnd(src string, j int) int {
	depth := 1
	for ; j < len(src); j++ {
		switch src[j] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return j
			}
		case '\'', '"':
			j = skipString(src, j)
		case '`':
			j = templateEnd(src, j)
		}
	}
	return j
}

var keyRe = regexp.MustCompile(`\$\{([^}]*)\}`)

// Keys lists the distinct ${...} expressions; non-identifiers need a Go placeholder.
func Keys(text string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, m := range keyRe.FindAllStringSubmatch(text, -1) {
		k := strings.TrimSpace(m[1])
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// Skeleton folds literals longer than 60 chars so the surrounding logic is easy to read.
func Skeleton(src string, lits []literal) string {
	var b strings.Builder
	last := 0
	for i, l := range lits {
		if len(l.text) <= 60 {
			continue
		}
		b.WriteString(src[last:l.start])
		fmt.Fprintf(&b, "<<T %d>>", i)
		last = l.start + len(l.text) + 2
	}
	b.WriteString(src[last:])
	return b.String()
}
