// Package flags ports utils/flags.ts (-sqlite, -cache, -quick, -agents, -cloud, -public, -force,
// -process_on, -env, db aspects): flags can go anywhere on the command line.
package flags

import "strings"

type Flags struct {
	DB        string // "postgres" | "sqlite"
	Cache     bool
	Quick     bool
	IsPublic  bool // -public (release -cloud): anyone may call its APIs
	Force     bool // -force (release -cloud): rewrite main.tf
	Agents    []string
	Aspects   []string // add_db aspects: "time_series", "vector"
	Cloud     string   // -cloud gcp|aws|azure (release)
	ProcessOn string   // -process_on lambda|cloud_run|container_app (add_worker)
	Env       string   // -env <env> (add_worker -process_on)
}

func defaults() Flags { return Flags{DB: "postgres", Agents: []string{"claude"}, Aspects: []string{}} }

var boolFlags = map[string]func(*Flags){
	"-sqlite": func(f *Flags) { f.DB = "sqlite" },
	"-cache":  func(f *Flags) { f.Cache = true },
	"-quick":  func(f *Flags) { f.Quick = true },
	"-public": func(f *Flags) { f.IsPublic = true },
	"-force":  func(f *Flags) { f.Force = true },
}

var valueFlags = map[string]func(*Flags, string){
	"-agents":     func(f *Flags, v string) { f.Agents = splitAgents(v) },
	"-cloud":      func(f *Flags, v string) { f.Cloud = strings.ToLower(strings.TrimSpace(v)) },
	"-process_on": func(f *Flags, v string) { f.ProcessOn = strings.ToLower(strings.TrimSpace(v)) },
	"-env":        func(f *Flags, v string) { f.Env = strings.ToLower(strings.TrimSpace(v)) },
}

// add_db aspects add up: -time_series -vector
var aspectFlags = map[string]string{
	"-time_series": "time_series",
	"-timeseries":  "time_series",
	"-vector":      "vector",
}

func isFlag(a string) bool {
	_, b := boolFlags[a]
	_, v := valueFlags[a]
	_, s := aspectFlags[a]
	return b || v || s
}

func hasAspect(f Flags, a string) bool {
	for _, x := range f.Aspects {
		if x == a {
			return true
		}
	}
	return false
}

func Parse(args []string) Flags {
	f := defaults()
	for i, a := range args {
		if set, ok := boolFlags[a]; ok {
			set(&f)
		}
		if set, ok := valueFlags[a]; ok && i+1 < len(args) && !isFlag(args[i+1]) {
			set(&f, args[i+1])
		}
		if aspect, ok := aspectFlags[a]; ok && !hasAspect(f, aspect) {
			f.Aspects = append(f.Aspects, aspect)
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

func splitAgents(v string) []string { return CommaList(strings.ToLower(v)) }

// CommaList ports utils/comma_list.ts: the trimmed items of a comma-separated list, without blanks.
func CommaList(text string) []string {
	out := []string{}
	for _, a := range strings.Split(text, ",") {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}
