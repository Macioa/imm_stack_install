// Package flags ports utils/flags.ts: flags can go anywhere on the command line.
package flags

import "strings"

type Flags struct {
	DB     string // "postgres" | "sqlite"
	Cache  bool
	Quick  bool
	Agents []string
}

func defaults() Flags { return Flags{DB: "postgres", Agents: []string{"claude"}} }

var boolFlags = map[string]func(*Flags){
	"-sqlite": func(f *Flags) { f.DB = "sqlite" },
	"-cache":  func(f *Flags) { f.Cache = true },
	"-quick":  func(f *Flags) { f.Quick = true },
}

var valueFlags = map[string]func(*Flags, string){
	"-agents": func(f *Flags, v string) { f.Agents = splitAgents(v) },
}

func isFlag(a string) bool { _, b := boolFlags[a]; _, v := valueFlags[a]; return b || v }

func Parse(args []string) Flags {
	f := defaults()
	for i, a := range args {
		if set, ok := boolFlags[a]; ok {
			set(&f)
		}
		if set, ok := valueFlags[a]; ok && i+1 < len(args) && !isFlag(args[i+1]) {
			set(&f, args[i+1])
		}
	}
	return f
}

// Positional drops known flags and their values.
func Positional(args []string) []string {
	out := []string{}
	for i, a := range args {
		_, prevTakesValue := valueFlags[prev(args, i)]
		if !isFlag(a) && !prevTakesValue {
			out = append(out, a)
		}
	}
	return out
}

func prev(args []string, i int) string {
	if i == 0 {
		return ""
	}
	return args[i-1]
}

func splitAgents(v string) []string {
	out := []string{}
	for _, a := range strings.Split(v, ",") {
		if a = strings.ToLower(strings.TrimSpace(a)); a != "" {
			out = append(out, a)
		}
	}
	return out
}
