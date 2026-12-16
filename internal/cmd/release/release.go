// Package release ports commands/immutable_release.ts and composite/release/command.ts.
package release

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	rel "github.com/Macioa/imm_stack_install/internal/gen/release"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

var usage = strings.Join([]string{
	"Usage: immutable -release <env> [component,...] [android|ios] [-cloud gcp|aws|azure]",
	"Example: immutable -release prod                      # every component but the mobile apps",
	"Example: immutable -release staging web,auth,auth_db -cloud gcp",
	"Example: immutable -release prod mobile               # a mobile app on its own, for Android (the default)",
	"Example: immutable -release prod mobile ios           # the steps to build it for iOS on a Mac",
}, "\n")

var envRe = regexp.MustCompile(`^[a-z0-9_]+$`)

type args struct{ env, names, cloud, platform string }

func parse(argv []string) args {
	pos := flags.Positional(argv)
	for i := range pos {
		pos[i] = strings.ToLower(pos[i])
	}
	a := args{platform: "android", cloud: flags.Parse(argv).Cloud}
	for i, p := range pos {
		switch i {
		case 0:
			a.env = p
		case 1:
			a.names = p
		case 2:
			a.platform = p
		}
	}
	return a
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// badArgs ports exit_if_bad_release_args
func badArgs(a args) error {
	switch {
	case a.env == "" || !envRe.MatchString(a.env):
		return fmt.Errorf("%s", usage)
	case a.cloud != "" && !contains(rel.Clouds, a.cloud):
		return fmt.Errorf("-cloud must be one of: %s", strings.Join(rel.Clouds, ", "))
	case !contains(rel.Platforms, a.platform):
		return fmt.Errorf("The platform must be one of: %s", strings.Join(rel.Platforms, ", "))
	}
	return nil
}

func splitNames(s string) []string {
	out := []string{}
	for _, n := range strings.Split(s, ",") {
		if n != "" {
			out = append(out, n)
		}
	}
	return out
}

func Run(argv []string) error {
	a := parse(argv)
	if err := badArgs(a); err != nil {
		return err
	}
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	res, err := rel.Run(app, a.env, splitNames(a.names), a.cloud, a.platform)
	if err != nil {
		return err
	}
	switch {
	case len(res.Release.Components) == 0:
		return fmt.Errorf("No components match: %s", a.names)
	case res.Error != "":
		return fmt.Errorf("%s", res.Error)
	case len(res.Notes) > 0:
		logx.Log(1, "GREEN", "\n"+strings.Join(res.Notes, "\n")+"\n")
		return nil
	}
	if err := history.Write(app.UmbrellaDir, "release_"+a.env); err != nil {
		return err
	}
	for _, db := range rel.TimeSeriesUnsupported(a.cloud, res.Release.Components) {
		logx.Log(1, "YELLOW", "\nWARNING: "+rel.TimeSeriesWarning(a.cloud, db))
	}
	if a.cloud != "" {
		for _, w := range rel.QueueWarnings(app, res.Release, a.cloud) {
			logx.Log(1, "YELLOW", "\nWARNING: "+w)
		}
	}
	if len(res.Files) == 0 {
		logx.Log(1, "GREEN", "\n\nRelease files already exist for "+a.env+": left as they are.\n")
		return nil
	}
	lines := []string{}
	for _, f := range res.Files {
		lines = append(lines, "  "+f)
	}
	logx.Log(1, "GREEN", "\n\nRelease written:\n"+strings.Join(lines, "\n")+"\n")
	return nil
}
