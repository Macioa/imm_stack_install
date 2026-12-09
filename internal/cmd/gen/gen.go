// Package gen ports commands/immutable_gen.ts with composite/gen_react and composite/gen_phoenix.
package gen

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/phoenix"
	"github.com/Macioa/imm_stack_install/internal/gen/react"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

func Run(args []string) error {
	pos := flags.Positional(args)
	if len(pos) == 0 {
		return fmt.Errorf("please provide the input file path as an argument")
	}
	path, _ := filepath.Abs(pos[0])
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	cmdutil.Quick(args, app.AppNameSnake, "gen")
	logx.Log(1, "GREEN", "\n Reading genfile...\n")
	g, types, err := genfile.Read(path, app)
	if err != nil {
		return err
	}
	if err := requireAuthForTags(g); err != nil {
		return err
	}
	err = cmdutil.Command(func() error {
		logx.Log(1, "BLUE", "\nGenerating front end components...")
		if err := genReact(g, types); err != nil {
			return err
		}
		logx.Log(1, "BLUE", "\nGenerating server components...")
		return genPhx(g, types)
	})
	if err != nil {
		return err
	}
	_ = history.Write(app.UmbrellaDir, "generate_"+g.Name.SingleSnake)
	logx.Log(1, "GREEN", "\nGeneration Complete.\n\nGenerated "+g.Name.PluralUpperCamel+"\n")
	logx.Log(1, "TEAL", "    in "+app.AppNameCaps+" App\n")
	logx.Log(2, "YELLOW", "\nDon't forget to update your repository by running migrations:")
	logx.Log(4, "BLUE", "    yarn d.mig\n          or\n    mix ecto.migrate\n")
	return nil
}

// genReact ports composite/gen_react.
func genReact(g genfile.Generator, types genfile.Types) error {
	_ = os.MkdirAll(filepath.Join(g.App.LibDir, "lib/typescript/state"), 0o755)
	gen := g.Generate
	steps := []cmdutil.Step{}
	if gen.StateSlice != nil {
		steps = append(steps,
			func() (string, error) { return react.AddReducerToGlobal(g) },
			func() (string, error) { return "", react.GenEntityStore(g, types) })
	}
	if gen.DemoComponents && gen.StateSlice != nil && (gen.Requests != nil || gen.LiveRequests != nil) {
		steps = append(steps, func() (string, error) { return "", react.GenDemoComponents(g, types) })
	}
	if gen.Requests != nil {
		steps = append(steps,
			func() (string, error) { return react.GenEntityRequests(g) },
			func() (string, error) { return react.GenEntityApiResponse(g) })
	}
	if gen.LiveRequests != nil && gen.StateSlice != nil {
		steps = append(steps, func() (string, error) { return react.GenEntityLiveRequests(g) })
	}
	return cmdutil.Parallel(steps...)
}

// genPhx ports composite/gen_phoenix: schema first, then context, then controller pieces.
func genPhx(g genfile.Generator, types genfile.Types) error {
	gen := g.Generate
	if err := phoenix.InjectGenDb(g); err != nil {
		return err
	}
	if err := phoenix.InjectGenApiAuth(g); err != nil {
		return err
	}
	if gen.Schema != "" {
		existed := phoenix.SchemaExists(g)
		if _, err := phoenix.GenSchema(g, types); err != nil {
			return err
		}
		if !existed {
			if _, err := phoenix.MarkSchema(g); err != nil {
				return err
			}
		}
	}
	if gen.Context != nil {
		if _, err := phoenix.GenPhxContext(g); err != nil {
			return err
		}
		if gen.Test {
			if _, err := phoenix.GenPhxContextTest(g, types); err != nil {
				return err
			}
		}
	}
	if gen.HttpController != nil {
		err := cmdutil.Parallel(
			func() (string, error) { return phoenix.GenPhxController(g) },
			func() (string, error) { return phoenix.GenJsonHandler(g, types) },
			func() (string, error) { return phoenix.InjectRouter(g) },
		)
		if err != nil {
			return err
		}
	}
	if gen.Live == nil {
		return nil
	}
	// After InjectRouter: both edit the router. The stream sends the API's JSON, so live writes it too.
	steps := []cmdutil.Step{
		func() (string, error) { return phoenix.GenPhxLive(g) },
		func() (string, error) { return phoenix.InjectLiveRouter(g) },
	}
	if gen.HttpController == nil {
		steps = append(steps, func() (string, error) { return phoenix.GenJsonHandler(g, types) })
	}
	return cmdutil.Parallel(steps...)
}

// requireAuthForTags: tags are not checked against the database (they may be added later), only
// that the auth app exists.
func requireAuthForTags(g genfile.Generator) error {
	tags := []string{}
	if g.Generate.HttpController != nil {
		tags = append(tags, g.Generate.HttpController.AuthTags...)
	}
	if g.Generate.Live != nil {
		tags = append(tags, g.Generate.Live.AuthTags...)
	}
	if len(tags) == 0 {
		return nil
	}
	if _, err := os.Stat(g.App.AuthAppDir); err == nil {
		return nil
	}
	raw, _ := json.Marshal(tags)
	return fmt.Errorf("auth_tags %s need the auth app: run immutable -add_auth first", raw)
}
