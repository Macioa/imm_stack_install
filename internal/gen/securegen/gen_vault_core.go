package securegen

// Ports generators/secure_gen/gen_vault_core.ts.

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

func vaultDir(a appdata.AppData) string {
	return filepath.Join(a.LibDir, "lib", a.AppNameSnake, "vault")
}

func vaultTestDir(a appdata.AppData) string {
	return filepath.Join(a.LibDir, "test", a.AppNameSnake, "vault")
}

func kindsDir(a appdata.AppData) string { return filepath.Join(vaultDir(a), "kinds") }

func contextModule(g Generator) string { return g.App.AppNameCamel + "." + g.Generate.Context }

var defmoduleRe = regexp.MustCompile(`defmodule\s+([\w.]+)\s+do`)

// kinds: [kind, context module] pairs from the kinds/ folder, plus this run's, sorted as JS
// sorts arrays (by their "kind,module" text).
func kinds(a appdata.AppData, kind, module string) [][2]string {
	dir := kindsDir(a)
	found := map[string]string{}
	order := []string{}
	set := func(k, m string) {
		if _, ok := found[k]; !ok {
			order = append(order, k)
		}
		found[k] = m
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		f := e.Name()
		if !strings.HasSuffix(f, ".ex") {
			continue
		}
		raw, _ := os.ReadFile(filepath.Join(dir, f))
		m := ""
		if hit := defmoduleRe.FindStringSubmatch(string(raw)); hit != nil {
			m = hit[1]
		}
		set(f[:len(f)-3], m)
	}
	set(kind, module)
	out := [][2]string{}
	for _, k := range order {
		if found[k] != "" {
			out = append(out, [2]string{k, found[k]})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i][0]+","+out[i][1] < out[j][0]+","+out[j][1] })
	return out
}

func registry(a appdata.AppData, kind, module string) string {
	clauses := []string{}
	for _, km := range kinds(a, kind, module) {
		clauses = append(clauses, `  def context("`+km[0]+`"), do: `+km[1])
	}
	return render("registry", tmpl.Merge(appVars(a), tmpl.Vars{"clauses": strings.Join(clauses, "\n")}))
}

// GenVaultCore writes the vault's shared modules once, and the registry each run.
func GenVaultCore(g Generator) error {
	a, caller := g.App, "gen_vault_core"
	dir, testDir, v := vaultDir(a), vaultTestDir(a), appVars(a)
	once := func(d, name, tmplName string) error {
		_, err := fsgen.GenerateOnce(d, name, render(tmplName, v), caller)
		return err
	}
	steps := []func() error{
		func() error { return once(dir, "token_store.ex", "token_store") },
		func() error { return once(dir, "guard.ex", "guard") },
		func() error { return once(dir, "tokens.ex", "tokens") },
		func() error { return once(dir, "cipher.ex", "cipher") },
		func() error { return once(dir, "encrypted.ex", "encrypted") },
		func() error {
			_, err := fsgen.Generate(dir, "registry.ex", registry(a, g.Name.SingleSnake, contextModule(g)), caller)
			return err
		},
		func() error { return once(testDir, "tokens_test.exs", "tokens_test") },
		func() error { return once(testDir, "cipher_test.exs", "cipher_test") },
		func() error { return once(testDir, "guard_test.exs", "guard_test") },
	}
	return sequence(steps)
}

func sequence(steps []func() error) error {
	for _, s := range steps {
		if err := s(); err != nil {
			return err
		}
	}
	return nil
}
