package release

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
)

// Ports injectors/release/inject_packages_to_dep_manager.ts.

// utils/imm_libs.ts immLibDep("imm_dep_manager")
var depManager = components.ImmLibDep("imm_dep_manager")

var depsBlock = regexp.MustCompile(`(defp deps do\s*\n\s*\[)([\s\S]*?)(\n\s*\]\s*\n\s*end)`)

// commentedDep is a dependency and the comment lines above it
type commentedDep struct {
	comments []string
	dep      string
}

// appPackages is an app's packages, in config :imm_dep_manager, packages: [app: [...]]
type appPackages struct {
	app  string
	list []commentedDep
}

func entries(block string) []commentedDep {
	done, comments := []commentedDep{}, []string{}
	for _, line := range strings.Split(block, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, "#"):
			comments = append(comments, line)
		default:
			done = append(done, commentedDep{comments, strings.TrimSuffix(line, ",")})
			comments = []string{}
		}
	}
	return done
}

var depName = regexp.MustCompile(`^\{:(\w+)`)

func (e commentedDep) name() string {
	if m := depName.FindStringSubmatch(e.dep); m != nil {
		return m[1]
	}
	return ""
}

var staysRe = regexp.MustCompile(`in_umbrella|only:|:imm_dep_manager`)

// Umbrella apps, test and dev tools, and imm_dep_manager itself stay in the app's mix.exs
func staysInApp(e commentedDep) bool { return staysRe.MatchString(e.dep) }

func renderEntries(list []commentedDep, indent string) string {
	out := []string{}
	for i, e := range list {
		comma := ""
		if i < len(list)-1 {
			comma = ","
		}
		lines := append(append([]string{}, e.comments...), e.dep+comma)
		for j, l := range lines {
			lines[j] = indent + l
		}
		out = append(out, strings.Join(lines, "\n"))
	}
	return strings.Join(out, "\n")
}

func renderGroups(groups []appPackages) string {
	out := []string{}
	for i, g := range groups {
		comma := ""
		if i < len(groups)-1 {
			comma = ","
		}
		out = append(out, "    "+g.app+": [\n"+renderEntries(g.list, "      ")+"\n    ]"+comma)
	}
	return strings.Join(out, "\n")
}

var groupRe = regexp.MustCompile(`(\w+):\s*\[`)

// groups parses `app: [ ... ]` groups, in order
func groups(text string) []appPackages {
	out := []appPackages{}
	for {
		m := groupRe.FindStringSubmatchIndex(text)
		if m == nil {
			return out
		}
		open := m[1] - 1
		close := closingBracket(text, open)
		if close < 0 {
			return out
		}
		out = append(out, appPackages{text[m[2]:m[3]], entries(text[open+1 : close])})
		text = text[close+1:]
	}
}

// movePackagesOut keeps only what stays in the app, plus imm_dep_manager; its packages go to moved
func movePackagesOut(content, app string, moved *[]appPackages) string {
	m := depsBlock.FindStringSubmatchIndex(content)
	if m == nil {
		return content
	}
	list := entries(content[m[4]:m[5]])
	out, kept := []commentedDep{}, []commentedDep{}
	for _, e := range list {
		switch {
		case !staysInApp(e):
			out = append(out, e)
		case e.name() != "imm_dep_manager":
			kept = append(kept, e)
		}
	}
	*moved = append(*moved, appPackages{app, out})
	// imm_dep_manager last, so anchor lines keep their trailing comma
	kept = append(kept, commentedDep{[]string{}, depManager})
	return content[:m[3]] + "\n" + renderEntries(kept, "      ") + content[m[6]:]
}

// entriesMissingFrom: the entries of list not already in current, each name once
func entriesMissingFrom(current *appPackages, list []commentedDep) []commentedDep {
	known := map[string]bool{}
	if current != nil {
		for _, e := range current.list {
			known[e.name()] = true
		}
	}
	out, seen := []commentedDep{}, map[string]bool{}
	for _, e := range list {
		if !known[e.name()] && !seen[e.name()] {
			out = append(out, e)
		}
		seen[e.name()] = true
	}
	return out
}

// mergeIntoExistingGroups: moved packages join their app's group; a package already in the group stays as it is
func mergeIntoExistingGroups(existing, moved []appPackages) []appPackages {
	all := append([]appPackages{}, existing...)
	for _, m := range moved {
		idx := -1
		for i := range all {
			if all[i].app == m.app {
				idx = i
				break
			}
		}
		if idx < 0 {
			all = append(all, appPackages{m.app, entriesMissingFrom(nil, m.list)})
			continue
		}
		all[idx] = appPackages{m.app, append(append([]commentedDep{}, all[idx].list...), entriesMissingFrom(&all[idx], m.list)...)}
	}
	out := []appPackages{}
	for _, g := range all {
		if len(g.list) > 0 {
			out = append(out, g)
		}
	}
	return out
}

func movePackagesIn(content string, moved []appPackages) string {
	if !strings.Contains(content, Packages) {
		return content
	}
	start := indexFrom(content, "[", indexFrom(content, "packages:", strings.Index(content, Packages)))
	end := closingBracket(content, start)
	if start < 0 || end < 0 {
		return content
	}
	all := mergeIntoExistingGroups(groups(content[start+1:end]), moved)
	return content[:start+1] + "\n" + renderGroups(all) + "\n  " + content[end:]
}

func umbrellaApps(umbrella string) []string {
	entries, _ := os.ReadDir(filepath.Join(umbrella, "apps"))
	out := []string{}
	for _, e := range entries {
		f := filepath.Join(umbrella, "apps", e.Name(), "mix.exs")
		if _, err := os.Stat(f); err == nil {
			out = append(out, f)
		}
	}
	return out
}

// InjectPackagesToDepManager ports inject_packages_to_dep_manager: every umbrella app's packages
// go to its group in config :imm_dep_manager, packages: [app: [...]]. Run after anything adds packages.
func InjectPackagesToDepManager(a appdata.AppData) ([]string, error) {
	files := umbrellaApps(a.UmbrellaDir)
	// Like the TS, format only the pending ones first (one pass), since matching expects formatted deps lists
	_ = fsgen.FormatPending(files)
	moved := []appPackages{}
	out := []string{}
	for _, file := range files {
		app := filepath.Base(filepath.Dir(file))
		f, err := fsgen.Inject(file, []fsgen.Injection{
			{Kind: fsgen.Replace, Fn: func(c string) string { return movePackagesOut(c, app, &moved) }},
		}, fsgen.InjectOpts{Caller: "move_packages_out"})
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	f, err := fsgen.Inject(filepath.Join(a.UmbrellaDir, "config", "config.exs"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: func(c string) string { return movePackagesIn(c, moved) }},
	}, fsgen.InjectOpts{Caller: "move_packages_in"})
	if err != nil {
		return nil, err
	}
	return append(out, f), nil
}
