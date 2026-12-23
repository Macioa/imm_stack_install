package injshared

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
)

func TestWithListEntry(t *testing.T) {
	apis := fsgen.MustRe(`(\bapis: \[)([^\]]*)(\])`, "")
	cases := map[string][3]string{
		"empty list":       {"apis: []", ":my_app_web", "apis: [:my_app_web]"},
		"appends":          {"apis: [:my_app_web]", ":my_app_billing", "apis: [:my_app_web, :my_app_billing]"},
		"trailing comma":   {"apis: [\n  :my_app_web,\n]", ":my_app_billing", "apis: [:my_app_web, :my_app_billing]"},
		"already listed":   {"apis: [:my_app_web]", ":my_app_web", "apis: [:my_app_web]"},
		"whole names only": {"apis: [:my_app_billing]", ":my_app_bill", "apis: [:my_app_billing, :my_app_bill]"},
		"missing list":     {"nothing", ":my_app_web", "nothing"},
	}
	for name, c := range cases {
		if got := WithListEntry("graphql.ex", apis, c[1], c[1])(c[0]); got != c[2] {
			t.Errorf("%s: got %q want %q", name, got, c[2])
		}
	}
	repos := fsgen.MustRe(`(\brepos: \[)([^\]]*)(\])`, "")
	in := "repos: [{MyApp.Billing, MyApp.Repo}]"
	if got := WithListEntry("f", repos, "MyApp.Bill", "{MyApp.Bill, MyApp.Repo}")(in); got != "repos: [{MyApp.Billing, MyApp.Repo}, {MyApp.Bill, MyApp.Repo}]" {
		t.Errorf("dotted name: %q", got)
	}
	if got := WithListEntry("f", repos, "MyApp.Billing", "x")(in); got != in {
		t.Errorf("dotted name listed: %q", got)
	}
}

func TestApplyEdits(t *testing.T) {
	add := func(s string) Edit { return func(c string) string { return c + s } }
	if got := ApplyEdits([]Edit{add("a"), add("b")})("-"); got != "-ab" {
		t.Fatalf("got %q", got)
	}
}

func TestApiScope(t *testing.T) {
	re := fsgen.MustRe(ApiScope, ApiScopeFlags)
	router := "  @moduledoc \"\"\"\n      scope \"/api\", MyAppWeb do\n  \"\"\"\n" +
		"  scope \"/api\", MyAppWeb do\n    pipe_through(:api)\n\n    get \"/x\", X, :y\n  end\n"
	m, _ := re.FindStringMatch(router)
	if m == nil || m.String() != "  scope \"/api\", MyAppWeb do\n    pipe_through(:api)" {
		t.Fatalf("formatted scope: %v", m)
	}
	plain, _ := re.FindStringMatch("  scope \"/api\", MyAppWeb do\n    pipe_through :api\n  end\n")
	if plain == nil || plain.String() != "  scope \"/api\", MyAppWeb do\n    pipe_through :api" {
		t.Fatalf("unformatted scope: %v", plain)
	}
}

func TestInsertOnceBefore(t *testing.T) {
	b := Block{Marker: ":limit", Block: "config :my_app, :limit, 10\n"}
	in := "import Config\n\n" + ProdBlock + "  x\nend\n"
	want := "import Config\n\nconfig :my_app, :limit, 10\n\n" + ProdBlock + "  x\nend\n"
	got := InsertOnceBefore(ProdBlock, b)(in)
	if got != want {
		t.Fatalf("got %q", got)
	}
	if InsertOnceBefore(ProdBlock, b)(got) != got {
		t.Fatal("not idempotent")
	}
	if InsertOnceBefore(ProdBlock, b)("import Config\n") != "import Config\n" {
		t.Fatal("no anchor: unchanged")
	}
}

func TestInjectRuntimeConfig(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config", "runtime.exs")
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	loader := "MyApp.Settings.load!(config_env: config_env(), config_dir: __DIR__)\n"
	_ = os.WriteFile(file, []byte("import Config\n"+loader+"\n"+ProdBlock+"end\n"), 0o644)
	a := appdata.AppData{UmbrellaDir: dir}
	if _, err := InjectBeforeProd(a, Block{":limit", "config :my_app, :limit, 10\n"}, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := InjectAfterSettings(a, Block{":mail", "config :my_app, :mail, 1\n"}, "test"); err != nil {
		t.Fatal(err)
	}
	again, err := InjectAfterSettings(a, Block{":mail", "config :my_app, :mail, 1\n"}, "test")
	if err != nil || len(again) != 0 {
		t.Fatalf("rerun: %v %v", again, err)
	}
	raw, _ := os.ReadFile(file)
	want := "import Config\n" + loader + "config :my_app, :mail, 1\n\nconfig :my_app, :limit, 10\n\n" + ProdBlock + "end\n"
	if string(raw) != want {
		t.Fatalf("got %q\nwant %q", raw, want)
	}
	_ = os.WriteFile(file, []byte("import Config\n"), 0o644)
	if _, err := InjectAfterSettings(a, Block{":mail", "x"}, "test"); err == nil {
		t.Fatal("no loader: want an error")
	}
}
