package phoenix

// Ports injectors/gen_phoenix/inject_gen_db.ts and inject_gen_api_auth.ts.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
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
	mainModeRe = regexp.MustCompile(`(Ecto\.Adapters\.SQL\.Sandbox\.mode\([^\n]*\n)`)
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
					return m[1] + "Ecto.Adapters.SQL.Sandbox.mode(" + d.Repo + ", :manual)\n"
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

// InjectGenApiAuth ports inject_gen_api_auth: an add_api app with auth_tags depends on the auth
// app and gets the ApiAuth plug that signs users in.
func InjectGenApiAuth(g genfile.Generator) error {
	t, a := g.Target, g.App
	if g.Generate.HttpController == nil || len(g.Generate.HttpController.AuthTags) == 0 || t.Api == "web" {
		return nil
	}
	dep := "{:" + a.AppNameSnake + "_auth, in_umbrella: true}"
	coreDep := regexp.MustCompile(`(\{:` + regexp.QuoteMeta(a.AppNameSnake) + `, in_umbrella: true\},?\n)`)
	if _, err := fsgen.Inject(filepath.Join(t.WebDir, "mix.exs"), []fsgen.Injection{{Kind: fsgen.Replace, Fn: func(c string) string {
		if strings.Contains(c, dep) {
			return c
		}
		return replaceFirst(coreDep, c, func(m []string) string { return m[1] + "      " + dep + ",\n" })
	}}}, fsgen.InjectOpts{Caller: "inject_gen_api_auth"}); err != nil {
		return err
	}
	plug := filepath.Join(t.WebDir, "lib", t.WebLib, "plugs", "api_auth.ex")
	if fileExists(plug) {
		return nil
	}
	_, err := fsgen.Generate(filepath.Dir(plug), "api_auth.ex",
		render("api_auth", tmpl.Vars{"Web": t.WebModule, "AuthWeb": "AuthWeb"}), "inject_gen_api_auth")
	return err
}
