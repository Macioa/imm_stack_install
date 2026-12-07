// Package genchannel ports commands/immutable_gen_channel.ts.
package genchannel

import (
	"fmt"
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/channel"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
)

func Run(args []string) error {
	pos := flags.Positional(args)
	if len(pos) == 0 {
		return fmt.Errorf("please provide a channel name as an argument")
	}
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	n := names.FromSingularSnake(pos[0])
	if err := cmdutil.NameInUse([]string{filepath.Join(app.WebDir, "lib/channels", n.SingleSnake+"_channel.ex")}, "Channel", n.SingleSnake); err != nil {
		return err
	}
	cmdutil.Quick(args, app.AppNameSnake, "gen_channel")
	logx.Log(1, "GREEN", "\n Generating "+n.SingleSnake+" Channel...\n")
	err = cmdutil.Command(func() error {
		return cmdutil.Parallel(
			func() (string, error) { return channel.GenPhxChannel(n, app) },
			func() (string, error) { return channel.GenReactChannel(n, app) },
			func() (string, error) { return channel.InjectChannelToSocket(n, app) },
			func() (string, error) { return channel.GenDemoComponent(n, app) },
			func() (string, error) { return channel.GenPhxChannelCase(app) },
			func() (string, error) { return channel.GenPhxChannelTest(n, app) },
			func() (string, error) { return channel.GenPhxChannelClusterTest(n, app) },
		)
	})
	if err != nil {
		return err
	}
	_ = history.Write(app.UmbrellaDir, "generate_"+n.SingleSnake+"_channel")
	logx.Log(1, "GREEN", "\n "+n.SingleUpperCamel+" Channel Complete\n")
	return nil
}
