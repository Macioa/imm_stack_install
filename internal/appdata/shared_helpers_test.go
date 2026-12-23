package appdata

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHasAuthApp(t *testing.T) {
	dir := t.TempDir()
	a := AppData{AuthAppDir: filepath.Join(dir, "my_app_auth")}
	if HasAuthApp(a) {
		t.Fatal("no auth app yet")
	}
	_ = os.MkdirAll(a.AuthAppDir, 0o755)
	if !HasAuthApp(a) {
		t.Fatal("auth app exists")
	}
}

func TestGraphqlNames(t *testing.T) {
	apps := filepath.Join(t.TempDir(), "apps")
	a := AppData{AppNameSnake: "my_app", AppDir: apps}
	n := GraphqlNames(a)
	lib := filepath.Join(apps, "my_app_graphql", "lib", "my_app_graphql")
	want := GraphqlNameSet{
		GraphqlApp:      "my_app_graphql",
		GraphqlDir:      filepath.Join(apps, "my_app_graphql"),
		GraphqlLib:      lib,
		GraphqlFile:     filepath.Join(lib, "graphql.ex"),
		GraphqlAuthFile: filepath.Join(lib, "graphql", "auth.ex"),
		GraphqlRouter:   filepath.Join(lib, "router.ex"),
		GraphqlTestFile: filepath.Join(apps, "my_app_graphql", "test", "my_app_graphql", "graphql_test.exs"),
	}
	if n != want {
		t.Fatalf("got %+v", n)
	}
	if HasGraphql(a) {
		t.Fatal("no graphql app yet")
	}
	_ = os.MkdirAll(lib, 0o755)
	_ = os.WriteFile(n.GraphqlFile, []byte("x"), 0o644)
	if !HasGraphql(a) {
		t.Fatal("graphql app exists")
	}
}
