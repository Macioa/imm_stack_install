package versions

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Scanning ImmutableStack's sources for declared pins (port_*.json) and parsing lockfiles for
// resolved versions (bundle_*.json).

var (
	versionLine = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)
	// {:phoenix, "~> 1.8.17"} as the generators write mix deps
	hexDep = regexp.MustCompile(`\{:([a-z_0-9]+),\s*"((?:~>|>=|==|<=|>|<)?\s*\d+\.[^"]*)"`)
	// ectoSql: "~> 3.15" in a TS object, written into mix.exs through ${ectoSql}
	hexProp = regexp.MustCompile(`\b([a-z][A-Za-z0-9]*):\s*"((?:~>|>=|==)\s*\d[^"]*)"`)
	camel   = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	// "react-dom": "^19.3.1" as the generators write package.json deps
	npmDep = regexp.MustCompile(`"((?:@[a-z0-9._-]+/)?[a-z][a-z0-9._-]*)":\s*"([\^~]?\d[^"]*)"`)
	// "create-expo-app@5.0.0" / "oxfmt@0.20.0" pinned in a string
	npmAt = regexp.MustCompile(`"((?:@[a-z0-9._-]+/)?[a-z][a-z0-9._-]*)@([\^~]?\d[^"\s]*|sdk-\d+)"`)
	// imm_queue: "v1.1.0" in utils/imm_libs.ts: the Immutable libraries, git deps pinned to a tag
	immLib = regexp.MustCompile(`\b(imm_[a-z_0-9]+):\s*"(v\d[^"]*)"`)
	// "name": {:hex, :name, "1.2.3", in mix.lock
	mixLock = regexp.MustCompile(`^\s*"([a-z_0-9]+)":\s*\{:hex,\s*:[a-z_0-9]+,\s*"([^"]+)"`)
	// pnpm-lock.yaml v9 packages: entries, "  name@1.2.3:" or "  '@scope/name@1.2.3':"
	pnpmPkg = regexp.MustCompile(`^  '?((?:@[^@/\s']+/)?[^@\s']+)@([^(:'\s]+)`)
)

// npm keys that are package.json fields or test data, not packages
var notPackages = map[string]bool{"id": true, "exp": true, "version": true, "node": true, "engines": true}

// ReadVersionsSh parses export KEY="value" lines.
func ReadVersionsSh(file string) (map[string]string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if m := versionLine.FindStringSubmatch(strings.TrimRight(line, "\r")); m != nil {
			out[m[1]] = strings.Trim(m[2], `"' `)
		}
	}
	return out, nil
}

// ScanDeclared collects hex, npm and pinned-tool requirements from the .ts sources under dirs of
// src, skipping files keep rejects. A name written twice keeps every distinct requirement.
func ScanDeclared(src string, dirs []string, keep func(rel string) bool) (hex, npm, tools map[string]string) {
	hexSet, npmSet, toolSet := map[string]map[string]bool{}, map[string]map[string]bool{}, map[string]map[string]bool{}
	add := func(set map[string]map[string]bool, k, v string) {
		if set[k] == nil {
			set[k] = map[string]bool{}
		}
		set[k][strings.TrimSpace(v)] = true
	}
	for _, d := range dirs {
		_ = filepath.WalkDir(filepath.Join(src, d), func(path string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(path, ".ts") || strings.HasSuffix(path, ".test.ts") {
				return nil
			}
			rel, _ := filepath.Rel(src, path)
			if !keep(filepath.ToSlash(rel)) {
				return nil
			}
			raw, _ := os.ReadFile(path)
			s := string(raw)
			for _, m := range hexDep.FindAllStringSubmatch(s, -1) {
				add(hexSet, m[1], m[2])
			}
			for _, m := range hexProp.FindAllStringSubmatch(s, -1) {
				add(hexSet, strings.ToLower(camel.ReplaceAllString(m[1], "${1}_${2}")), m[2])
			}
			for _, m := range immLib.FindAllStringSubmatch(s, -1) {
				if strings.HasSuffix(m[1], "_ts") {
					add(npmSet, m[1], m[2])
				} else {
					add(hexSet, m[1], m[2])
				}
			}
			for _, m := range npmDep.FindAllStringSubmatch(s, -1) {
				if !notPackages[m[1]] {
					add(npmSet, m[1], m[2])
				}
			}
			for _, m := range npmAt.FindAllStringSubmatch(s, -1) {
				add(toolSet, m[1], m[2])
			}
			return nil
		})
	}
	return flatten(hexSet), flatten(npmSet), flatten(toolSet)
}

// MixLock reads resolved hex versions from a mix.lock.
func MixLock(file string) map[string]string {
	set := map[string]map[string]bool{}
	raw, _ := os.ReadFile(file)
	for _, line := range strings.Split(string(raw), "\n") {
		if m := mixLock.FindStringSubmatch(line); m != nil {
			set[m[1]] = map[string]bool{m[2]: true}
		}
	}
	return flatten(set)
}

// PnpmLock reads resolved npm versions from the packages: section of a pnpm-lock.yaml.
func PnpmLock(file string) map[string]string {
	set := map[string]map[string]bool{}
	raw, _ := os.ReadFile(file)
	in := false
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r", ""), "\n") {
		switch {
		case line == "packages:":
			in = true
			continue
		case in && line != "" && !strings.HasPrefix(line, " "):
			in = false
		}
		if m := pnpmPkg.FindStringSubmatch(line); in && m != nil {
			if set[m[1]] == nil {
				set[m[1]] = map[string]bool{}
			}
			set[m[1]][m[2]] = true
		}
	}
	return flatten(set)
}

// Merge adds b into a (comma joining distinct values) and returns a.
func Merge(a, b map[string]string) map[string]string {
	set := map[string]map[string]bool{}
	for _, m := range []map[string]string{a, b} {
		for k, v := range m {
			if set[k] == nil {
				set[k] = map[string]bool{}
			}
			for _, part := range strings.Split(v, ", ") {
				set[k][part] = true
			}
		}
	}
	return flatten(set)
}

func flatten(set map[string]map[string]bool) map[string]string {
	out := map[string]string{}
	for k, vs := range set {
		list := []string{}
		for v := range vs {
			list = append(list, v)
		}
		sort.Strings(list)
		out[k] = strings.Join(list, ", ")
	}
	return out
}
