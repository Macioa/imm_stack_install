package injshared

// Ports injectors/shared/router_scopes.ts: finds the scopes of a router.ex that routes are added to.

// ApiScope ports API_SCOPE (JS syntax, with ApiScopeFlags): the /api scope in the code, not the one
// in the moduledoc's example, with or without the formatter's parentheses.
const ApiScope = `^  scope "\/api", [\w.]+ do\n\s*pipe_through[\s(]{1,3}:api\)?(?=\s*\n)`

// ApiScopeFlags: the flags of API_SCOPE.
const ApiScopeFlags = "m"
