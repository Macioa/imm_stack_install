// Package genfile ports commands/immutable_genfile.ts.
package genfile

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dlclark/regexp2"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

//go:embed genfile.tmpl
var template string

func Run(args []string) error {
	pos := flags.Positional(args)
	if len(pos) == 0 {
		return fmt.Errorf("please provide a name as an argument")
	}
	name := pos[0]
	cwd, _ := os.Getwd()
	file := filepath.Join(cwd, ".genfile_"+name+".ts")
	app, _ := appdata.Read(cwd)
	snake := app.AppNameSnake
	if snake == "" {
		snake = "app"
	}
	cmdutil.Quick(args, snake, "genfile")
	if _, err := os.Stat(file); err == nil {
		return update(name, file)
	}
	return create(name, file)
}

func create(name, file string) error {
	vars := tmpl.Merge(tmpl.FromNames(names.FromSingularSnake(name)), tmpl.Vars{"genName": name})
	if err := os.WriteFile(file, []byte(tmpl.Must(template, vars)), 0o644); err != nil {
		return err
	}
	logx.Log(1, "GREEN", "\nCreated .genfile_"+name+".ts")
	logx.Log(1, "BLUE", "    in "+file+"\n")
	return nil
}

var (
	interfaceRe = fsgen.MustRe(`interface \w+\s+extends GenType<.*?> \{\}`, "gs")
	nameRe      = fsgen.MustRe(`interface\s(\w+)`, "")
	attrRe      = fsgen.MustRe(`\w+\:\s\w+`, "gs")
	headerRe    = fsgen.MustRe(`interface\s(\w+).*?extends\sGenType<\{(.*?)\}?> \{\}`, "s")
)

// update copies ImmutableGlobal's fields into every empty GenType interface.
func update(name, file string) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	content := string(raw)
	interfaces := all(interfaceRe, content)
	global := ""
	for _, i := range interfaces {
		if first(nameRe, i, 1) == "ImmutableGlobal" {
			global = attrs(i)
		}
	}
	updated := content
	for _, i := range interfaces {
		if attrs(i) != "" || global == "" {
			continue
		}
		iname := first(headerRe, i, 1)
		updated = strings.Replace(updated, i, "interface "+iname+" extends GenType<{\n"+global+"\n}> {}", 1)
	}
	if err := os.WriteFile(file, []byte(updated), 0o644); err != nil {
		return err
	}
	logx.Log(1, "GREEN", "\nUpdated .genfile_"+name+".ts")
	logx.Log(1, "BLUE", "    in "+file+"\n")
	return nil
}

func attrs(s string) string { return strings.Join(all(attrRe, s), "\n") }

func all(re *regexp2.Regexp, s string) []string {
	out := []string{}
	m, _ := re.FindStringMatch(s)
	for m != nil {
		out = append(out, m.String())
		m, _ = re.FindNextMatch(m)
	}
	return out
}

func first(re *regexp2.Regexp, s string, group int) string {
	m, _ := re.FindStringMatch(s)
	if m == nil {
		return ""
	}
	return m.GroupByNumber(group).String()
}
