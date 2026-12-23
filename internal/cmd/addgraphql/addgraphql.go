// Package addgraphql ports commands/immutable_add_graphql.ts and composite/add_graphql/command.ts.
package addgraphql

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/graphql"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/knowngood"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/textutil"
)

const UsageLine = "-add_graphql [apis] [port] [-quick]   Add a GraphQL server (imm_ql) over the schemas the APIs use (default: web); then fill its whitelist and blacklist"

var usage = []string{
	"Usage: immutable -add_graphql [apis] [port] [-quick]",
	"Example: immutable -add_graphql                   # the schemas the main web app uses",
	"Example: immutable -add_graphql web partner 4010  # one server for two APIs, on port 4010",
}

const defaultApi = "web"

var numberRe = regexp.MustCompile(`^\d+$`)

// requirePortInRange ports requirePortInRange: the port arg as a number (0 for none), or an error
// when it is outside 1024-65535.
func requirePortInRange(arg string) (int, error) {
	if arg == "" {
		return 0, nil
	}
	port, err := strconv.Atoi(arg)
	if err != nil || port < 1024 || port > 65535 {
		return 0, fmt.Errorf("Invalid port: %s. Port must be between 1024 and 65535.", arg)
	}
	return port, nil
}

// ParseGraphqlArgs ports parse_graphql_args: a number is the server's port; every other argument
// names an API, and none means the main web app.
func ParseGraphqlArgs(args []string) ([]string, int, error) {
	ports, apis := []string{}, []string{}
	for _, arg := range args {
		if numberRe.MatchString(arg) {
			ports = append(ports, arg)
			continue
		}
		for _, name := range textutil.CommaList(arg) {
			if name = components.ToSnakeName(name); !slices.Contains(apis, name) {
				apis = append(apis, name)
			}
		}
	}
	port, err := requirePortInRange(strings.Join(ports[:min(len(ports), 1)], ""))
	switch {
	case err != nil:
		return nil, 0, err
	case len(ports) > 1:
		return nil, 0, components.Usage(usage)
	case len(apis) == 0:
		apis = []string{defaultApi}
	}
	return apis, port, nil
}

// ResolveApis ports resolve_apis: an API is named as in add_api (partner) or by its app
// (my_app_partner). An error on an unknown one.
func ResolveApis(a appdata.AppData, apis []string) ([]string, error) {
	known, names, unknown := graphql.GetApiNames(a), []string{}, []string{}
	for _, api := range apis {
		name := strings.TrimPrefix(api, a.AppNameSnake+"_")
		names = append(names, name)
		if !slices.Contains(known, name) {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		return nil, fmt.Errorf("Unknown API: %s\nAPIs in this project: %s", strings.Join(unknown, ", "), strings.Join(known, ", "))
	}
	return names, nil
}

func warnPortIgnored(port int) {
	if port != 0 {
		logx.Log(1, "YELLOW", "\nThe GraphQL server is there already and keeps its port: "+strconv.Itoa(port)+" was not used.\n")
	}
}

// Run ports run_add_graphql: adds the GraphQL server, or the APIs to the one there is.
func Run(args []string) error {
	given, port, err := ParseGraphqlArgs(flags.Positional(args))
	if err != nil {
		return err
	}
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	apis, err := ResolveApis(app, given)
	if err != nil {
		return err
	}
	n := appdata.GraphqlNames(app)
	if appdata.HasGraphql(app) {
		warnPortIgnored(port)
	}
	cmdutil.Quick(args, app.AppNameSnake, "add_graphql")
	logx.Log(1, "GREEN", "\n\n Generating GraphQL server: "+n.GraphqlApp+" for "+strings.Join(apis, ", ")+"\n\n")
	err = cmdutil.Command(func() error {
		if err := graphql.AddGraphql(app, apis, graphql.Opts{Port: port}); err != nil {
			return err
		}
		if err := knowngood.MixDepsGet(app.UmbrellaDir, "add_graphql", true); err != nil {
			return err
		}
		return history.Write(app.UmbrellaDir, "add_graphql_"+strings.Join(apis, "_"))
	})
	if err != nil {
		return err
	}
	logx.Log(1, "GREEN", "\n\nGraphQL server "+n.GraphqlApp+" covers "+strings.Join(apis, ", ")+": POST /graphql.\n")
	logx.Log(1, "YELLOW", "Every schema these APIs use is exposed. Update the whitelist and blacklist in "+n.GraphqlFile+", then check GraphqlWeb.GraphQL.list().\n")
	return nil
}
