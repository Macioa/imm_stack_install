// Package gen ports commands/immutable_gen.ts with composite/gen_react and composite/gen_phoenix.
package gen

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/appdata"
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
	if err := requireTenantSupport(g); err != nil {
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
	if g.Tenant {
		if _, err := phoenix.GenTenantRuntime(g); err != nil {
			return err
		}
		if err := phoenix.InjectTenant(g); err != nil {
			return err
		}
	}
	if gen.Schema != "" && phoenix.HasEmbedded(types) {
		if _, err := phoenix.GenEmbeddedSetup(g); err != nil {
			return err
		}
		if err := phoenix.InjectEmbedded(g); err != nil {
			return err
		}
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
	if gen.HttpController != nil || gen.Live != nil {
		if _, err := phoenix.GenAccessTagsMigration(g); err != nil {
			return err
		}
	}
	if gen.Live != nil {
		if err := genLiveAfterRouter(g, types); err != nil {
			return err
		}
	}
	if gen.HttpController != nil {
		return syncGraphql(g)
	}
	return nil
}

// genLiveAfterRouter ports gen_live_after_router: the LiveView stream, run after InjectRouter
// since both edit the router. The stream sends the API's JSON, so it writes the JSON handler when
// no controller did.
func genLiveAfterRouter(g genfile.Generator, types genfile.Types) error {
	steps := []cmdutil.Step{
		func() (string, error) { return phoenix.GenPhxLive(g) },
		func() (string, error) { return phoenix.GenPhxLiveAccessTests(g) },
		func() (string, error) { return phoenix.InjectLiveRouter(g) },
	}
	if g.Generate.HttpController == nil {
		steps = append(steps, func() (string, error) { return phoenix.GenJsonHandler(g, types) })
	}
	return cmdutil.Parallel(steps...)
}

// SyncGraphqlEntity is sync_graphql_entity (injectors/add_graphql): ImmQL finds a new entity of a
// covered API by itself, and this gives it its repo and rule. The add_graphql port sets it; until
// then gen leaves the GraphQL server as it is.
var SyncGraphqlEntity = func(a appdata.AppData, api, schema string) error { return nil }

// syncGraphql ports sync_graphql. Run last: it reads the rule in the controller and the repo in
// the context.
func syncGraphql(g genfile.Generator) error {
	return SyncGraphqlEntity(g.App, g.Target.Api, g.App.AppNameCamel+"."+g.Name.SingleUpperCamel)
}

// requireAuthForTags: tags need the auth app; gen registers them there (GenAccessTagsMigration).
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
	if appdata.HasAuthApp(g.App) {
		return nil
	}
	raw, _ := json.Marshal(tags)
	return fmt.Errorf("auth_tags %s need the auth app: run immutable -add_auth first", raw)
}

// tenantProblem: why the genfile cannot have tenant: true, if it cannot.
func tenantProblem(g genfile.Generator) string {
	if !appdata.HasAuthApp(g.App) {
		return "needs the auth app: run immutable -add_auth first"
	}
	if g.Generate.Live != nil || g.Generate.LiveRequests != nil {
		return "does not work with live or liveRequests, which would send every account's rows: remove them"
	}
	if g.Target.Db.Main {
		return ""
	}
	return `works only with the main database, not db: "` + g.Db + `"`
}

// requireTenantSupport stops before anything is written, so a refused genfile leaves the project
// as it was.
func requireTenantSupport(g genfile.Generator) error {
	if !g.Tenant {
		return nil
	}
	if problem := tenantProblem(g); problem != "" {
		return fmt.Errorf("tenant: true %s", problem)
	}
	return nil
}
