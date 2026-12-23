package components

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
)

// Ports injectors/release/inject_packages_to_dep_manager.ts.

var (
	depsBlock = regexp.MustCompile(`(defp deps do\s*\n\s*\[)([\s\S]*?)(\n\s*\]\s*\n\s*end)`)
	depName   = regexp.MustCompile(`^\{:(\w+)`)
	staysRe   = regexp.MustCompile(`in_umbrella|only:|:imm_dep_manager`)
	groupRe   = regexp.MustCompile(`(\w+):\s*\[`)
)

// commentedDep is a dependency and the comment lines above it.
type commentedDep struct {
	comments []string
	dep      string
}

// appPackages is an app's packages, in config :imm_dep_manager, packages: [app: [...]].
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

func name(e commentedDep) string {
	if m := depName.FindStringSubmatch(e.dep); m != nil {
		return m[1]
	}
	return ""
}

func staysInApp(e commentedDep) bool { return staysRe.MatchString(e.dep) }

func render(list []commentedDep, indent string) string {
	parts := make([]string, len(list))
	for i, e := range list {
		comma := ""
		if i < len(list)-1 {
			comma = ","
		}
		lines := append(append([]string{}, e.comments...), e.dep+comma)
		for j, l := range lines {
			lines[j] = indent + l
		}
		parts[i] = strings.Join(lines, "\n")
	}
	return strings.Join(parts, "\n")
}

func renderGroups(groups []appPackages) string {
	parts := make([]string, len(groups))
	for i, g := range groups {
		comma := ""
		if i < len(groups)-1 {
			comma = ","
		}
		parts[i] = "    " + g.app + ": [\n" + render(g.list, "      ") + "\n    ]" + comma
	}
	return strings.Join(parts, "\n")
}

// groups: `app: [ ... ]` groups, in order.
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

func umbrellaApps(umbrella string) []string {
	dirs, _ := os.ReadDir(filepath.Join(umbrella, "apps"))
	out := []string{}
	for _, d := range dirs {
		file := filepath.Join(umbrella, "apps", d.Name(), "mix.exs")
		if _, err := os.Stat(file); err == nil {
			out = append(out, file)
		}
	}
	return out
}

// movePackagesOut: the app keeps only what stays in it, plus imm_dep_manager; its packages go to moved.
func movePackagesOut(moved *[]appPackages, app string) func(string) string {
	return func(content string) string {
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
			case name(e) != "imm_dep_manager":
				kept = append(kept, e)
			}
		}
		*moved = append(*moved, appPackages{app, out})
		kept = append(kept, commentedDep{[]string{}, ImmLibDep("imm_dep_manager")})
		return content[:m[0]] + content[m[2]:m[3]] + "\n" + render(kept, "      ") + content[m[6]:m[7]] + content[m[1]:]
	}
}

func entriesMissingFrom(current *appPackages, list []commentedDep) []commentedDep {
	known := map[string]bool{}
	if current != nil {
		for _, e := range current.list {
			known[name(e)] = true
		}
	}
	out, seen := []commentedDep{}, map[string]bool{}
	for _, e := range list {
		n := name(e)
		if !known[n] && !seen[n] {
			out = append(out, e)
		}
		seen[n] = true
	}
	return out
}

// mergeIntoExistingGroups: moved packages join their app's group; a package already in the group stays as it is.
func mergeIntoExistingGroups(existing, moved []appPackages) []appPackages {
	all := append([]appPackages{}, existing...)
	for _, mv := range moved {
		idx := -1
		for i := range all {
			if all[i].app == mv.app {
				idx = i
				break
			}
		}
		if idx < 0 {
			all = append(all, appPackages{mv.app, entriesMissingFrom(nil, mv.list)})
			continue
		}
		added := entriesMissingFrom(&all[idx], mv.list)
		all[idx] = appPackages{mv.app, append(append([]commentedDep{}, all[idx].list...), added...)}
	}
	out := []appPackages{}
	for _, g := range all {
		if len(g.list) > 0 {
			out = append(out, g)
		}
	}
	return out
}

func movePackagesIn(moved []appPackages) func(string) string {
	return func(content string) string {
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
}

// InjectPackagesToDepManager ports inject_packages_to_dep_manager: every umbrella app's packages
// go to its group in config :imm_dep_manager. Pending mix.exs files are formatted first.
func InjectPackagesToDepManager(a appdata.AppData) ([]string, error) {
	moved := []appPackages{}
	out := []string{}
	apps := umbrellaApps(a.UmbrellaDir)
	if err := fsgen.FormatPending(apps); err != nil {
		return out, err
	}
	for _, file := range apps {
		f, err := fsgen.Inject(file, []fsgen.Injection{
			{Kind: fsgen.Replace, Fn: movePackagesOut(&moved, filepath.Base(filepath.Dir(file)))},
		}, fsgen.InjectOpts{FormatFirst: true, Caller: "move_packages_out"})
		if err != nil {
			return out, err
		}
		out = append(out, f)
	}
	f, err := fsgen.Inject(filepath.Join(a.UmbrellaDir, "config/config.exs"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: movePackagesIn(moved)},
	}, fsgen.InjectOpts{Caller: "move_packages_in"})
	return append(out, f), err
}
