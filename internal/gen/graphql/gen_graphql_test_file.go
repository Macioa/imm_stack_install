package graphql

// Ports generators/add_graphql/gen_graphql_test.ts (a Go file named *_test.go would be a test).

import (
	"path/filepath"
	"regexp"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

var answersTestRe = regexp.MustCompile(`\r?\n  test "POST /graphql answers[^"]*"[\s\S]*?\n  end\r?\n`)

// WithSignedOutTest ports with_signed_out_test: the test of a server made before the project had
// auth, once requests need a sign-in.
func WithSignedOutTest(content string) string {
	loc := answersTestRe.FindStringIndex(content)
	if loc == nil {
		return content
	}
	return content[:loc[0]] + render("signed_out_test", nil) + content[loc[1]:]
}

func testContent(a appdata.AppData) string {
	which := "answers_test"
	if appdata.HasAuthApp(a) {
		which = "signed_out_test"
	}
	return render("graphql_test", tmpl.Vars{"has_auth_app(appData) ? signedOutTest : answersTest": render(which, nil)})
}

// GenGraphqlTest ports gen_graphql_test: what a request without a sign-in gets, and that the lists
// name schemas the APIs use. It is written once.
func GenGraphqlTest(a appdata.AppData) (string, error) {
	n := appdata.GraphqlNames(a)
	return fsgen.GenerateOnce(filepath.Join(n.GraphqlDir, "test", n.GraphqlApp), "graphql_test.exs", testContent(a), "gen_graphql_test")
}
