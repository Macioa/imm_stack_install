package commands

import (
	cmdgen "github.com/Macioa/imm_stack_install/internal/cmd/gen"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
	"github.com/Macioa/imm_stack_install/internal/gen/auth"
	"github.com/Macioa/imm_stack_install/internal/gen/graphql"
)

// The GraphQL server's sync steps live in gen/graphql, which imports gen/phoenix and gen/api, so
// gen and add_auth reach them through hook variables set here (TS: composite/gen_phoenix and
// composite/add_auth call sync_graphql_entity and sync_graphql_auth directly).
func init() {
	cmdgen.SyncGraphqlEntity = graphql.SyncGraphqlEntity
	auth.SyncGraphqlAuth = func(a api.ApiAppData) error { return graphql.SyncGraphqlAuth(a.AppData) }
}
