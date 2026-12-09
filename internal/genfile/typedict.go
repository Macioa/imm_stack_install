package genfile

import (
	"regexp"
	"strings"

	"github.com/dlclark/regexp2"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
)

// Field is one key/value of a type, in source order (JS objects keep insertion order).
type Field struct{ Key, Value string }

// TypeDict ports { name, ts, ex } with ordered fields.
type TypeDict struct {
	Name string
	TS   []Field
	EX   []Field
}

// Types is GenTypes keyed by ImmutableGlobal, AppState, InitialAppState, Schema, DatabaseTable, TsType.
type Types map[string]*TypeDict

func ReadAllTypes(content string, dict map[string]string) Types {
	out := genTypes(content, dict)
	for k, v := range initialAppState(content) {
		out[k] = v
	}
	return out
}

var genTypeRe = fsgen.MustRe(`(interface\s+)(\w+)(\s+extends\s+GenType\<\{\s+)([\s\S]*?)(\s+\}\>\s*\{\})`, "g")
var initialRe = fsgen.MustRe(`(interface\s+)(InitialAppState)(\s+extends\s+AppState\s*\{\s*)([^\>]*?)(\s*\}\s+\w+)`, "g")

func genTypes(content string, dict map[string]string) Types {
	out := Types{}
	each(genTypeRe, content, func(m *regexp2.Match) {
		name := m.GroupByNumber(2).String()
		t := interpret(name, m.GroupByNumber(4).String(), dict)
		if len(t.TS) > 0 || len(t.EX) > 0 {
			out[name] = t
		}
	})
	return out
}

func initialAppState(content string) Types {
	out := Types{}
	each(initialRe, content, func(m *regexp2.Match) {
		t := interpret("InitialAppState", m.GroupByNumber(4).String(), nil)
		if len(t.TS) > 0 || len(t.EX) > 0 {
			out["InitialAppState"] = t
		}
	})
	return out
}

var (
	commentRe  = fsgen.MustRe(`\/\/.*|\/\*[\s\S]*?\*\/`, "g")
	trailingRe = fsgen.MustRe(`[;,]\s*(?=$)`, "gm")
	pairRe     = fsgen.MustRe(`^\s*\"?(\w+)\"?\s*:\s*(.*?)\s*$`, "gm")
)

func interpret(name, definition string, dict map[string]string) *TypeDict {
	s := fsgen.JSReplace(commentRe, "g", definition, "")
	s = strings.TrimSpace(fsgen.JSReplace(trailingRe, "gm", s, ""))
	t := &TypeDict{Name: name}
	each(pairRe, s, func(m *regexp2.Match) {
		key := m.GroupByNumber(1).String()
		value := strings.TrimSpace(m.GroupByNumber(2).String())
		ts := tsType(value, dict)
		t.EX = set(t.EX, key, value)
		t.TS = set(t.TS, key, ts)
	})
	return t
}

var arrayRe = regexp.MustCompile(`^array(?:<\s*(\w+)\s*>)?$`)

// ArrayInner ports arrayInner: array<integer> -> integer, a bare array -> string; "" for other types.
func ArrayInner(t string) string {
	m := arrayRe.FindStringSubmatch(t)
	switch {
	case m == nil:
		return ""
	case m[1] == "":
		return "string"
	}
	return m[1]
}

// tsType ports tsType: the TypeScript type of a genfile type, array<integer> -> number[].
func tsType(t string, dict map[string]string) string {
	if inner := ArrayInner(t); inner != "" {
		return tsType(inner, dict) + "[]"
	}
	if v, ok := dict[t]; ok && v != "" {
		return v
	}
	return t
}

// set mirrors {...obj, [key]: value}: a repeated key keeps its first position.
func set(fields []Field, key, value string) []Field {
	for i, f := range fields {
		if f.Key == key {
			fields[i].Value = value
			return fields
		}
	}
	return append(fields, Field{key, value})
}

var brandRe = fsgen.MustRe(`type\s(\w+)\s=\s(\w+)\s&\s\{\s__brand\:`, "gs")

// TypeEquivalents maps Elixir primitive names to their TS types from the PRIMITIVES block.
func TypeEquivalents(content string) map[string]string {
	out := map[string]string{}
	each(brandRe, content, func(m *regexp2.Match) {
		out[m.GroupByNumber(1).String()] = m.GroupByNumber(2).String()
	})
	return out
}

func each(re *regexp2.Regexp, s string, fn func(*regexp2.Match)) {
	m, _ := re.FindStringMatch(s)
	for m != nil {
		fn(m)
		m, _ = re.FindNextMatch(m)
	}
}

// Get returns a field value by key.
func Get(fields []Field, key string) (string, bool) {
	for _, f := range fields {
		if f.Key == key {
			return f.Value, true
		}
	}
	return "", false
}
