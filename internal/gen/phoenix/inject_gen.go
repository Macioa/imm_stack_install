package phoenix

// Ports injectors/gen_phoenix/inject_gen_db.ts.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
)

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// once applies edit to file unless marker is already there.
func once(file, marker, caller string, edit func(string) string) (string, error) {
	if !fileExists(file) {
		return "", nil
	}
	return fsgen.Inject(file, []fsgen.Injection{{Kind: fsgen.Replace, Fn: func(c string) string {
		if strings.Contains(c, marker) {
			return c
		}
		return edit(c)
	}}}, fsgen.InjectOpts{Caller: caller})
}

// replaceFirst is String.replace with a non-global regex and a literal replacement after $1.
func replaceFirst(re *regexp.Regexp, s string, fn func(m []string) string) string {
	loc := re.FindStringSubmatchIndex(s)
	if loc == nil {
		return s
	}
	groups := make([]string, len(loc)/2)
	for i := range groups {
		if loc[2*i] >= 0 {
			groups[i] = s[loc[2*i]:loc[2*i+1]]
		}
	}
	return s[:loc[0]] + fn(groups) + s[loc[1]:]
}

var (
	ownerRe    = regexp.MustCompile(`( *)pid = Ecto\.Adapters\.SQL\.Sandbox\.start_owner!\([^\n]*\n *on_exit\([^\n]*\n`)
	mainModeRe = regexp.MustCompile(`( *)(Ecto\.Adapters\.SQL\.Sandbox\.mode\([^\n]*\n)`)
	endRe      = regexp.MustCompile(`\nend\s*$`)
)

// InjectGenDb ports inject_gen_db: an add_db database becomes a dep of the core app, gets its
// sandbox owner and mode in tests, and paginates with Scrivener.
func InjectGenDb(g genfile.Generator) error {
	d, a := g.Target.Db, g.App
	if d.Main {
		return nil
	}
	dep := "{:" + d.OtpApp + ", in_umbrella: true}"
	mainDep := regexp.MustCompile(`(\{:` + regexp.QuoteMeta(a.AppNameSnake) + `_db, in_umbrella: true\},?\n)`)
	steps := []func() (string, error){
		func() (string, error) {
			return once(filepath.Join(a.LibDir, "mix.exs"), dep, "inject_gen_db", func(c string) string {
				return replaceFirst(mainDep, c, func(m []string) string { return m[1] + "      " + dep + ",\n" })
			})
		},
		func() (string, error) {
			return once(filepath.Join(a.LibDir, "test/support/data_case.ex"), "start_owner!("+d.Repo+",", "inject_gen_db", func(c string) string {
				return replaceFirst(ownerRe, c, func(m []string) string {
					return m[0] + m[1] + d.OtpApp + "_pid = Ecto.Adapters.SQL.Sandbox.start_owner!(" + d.Repo + ", shared: not tags[:async])\n" +
						m[1] + "on_exit(fn -> Ecto.Adapters.SQL.Sandbox.stop_owner(" + d.OtpApp + "_pid) end)\n"
				})
			})
		},
		// The generated context paginates through the repo, as the main Repo does
		func() (string, error) {
			return once(filepath.Join(d.DbDir, "lib", a.AppNameSnake, d.RepoFile), "use Scrivener", "inject_gen_db", func(c string) string {
				return replaceFirst(endRe, c, func(_ []string) string { return "\n\n  use Scrivener\nend\n" })
			})
		},
		func() (string, error) {
			return once(filepath.Join(a.LibDir, "test/test_helper.exs"), "mode("+d.Repo+",", "inject_gen_db", func(c string) string {
				return replaceFirst(mainModeRe, c, func(m []string) string {
					return m[1] + m[2] + m[1] + "Ecto.Adapters.SQL.Sandbox.mode(" + d.Repo + ", :manual)\n"
				})
			})
		},
	}
	for _, s := range steps {
		if _, err := s(); err != nil {
			return err
		}
	}
	return nil
}
