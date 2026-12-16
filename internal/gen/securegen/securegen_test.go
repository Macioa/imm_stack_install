package securegen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/names"
)

const genfileWithRules = `
interface ImmutableGlobal
  extends GenType<{
    secret: string;
    pin_code: string;
  }> {}

const Immutable: ImmutableGenerator = {
  name: "api_key",
  api: "",
  db: "",
  ui: [],
  auth_tags: ["admin", "billing:read", " "],
  validation: {
    secret: {
      required: true,
      maxLength: 4096.0,
      // pattern: "^x$",
    },
    pin_code: {
      minLength: 4,
      pattern: "^\\d+#{x}$",
      patternFlags: "ig",
      errorMessage: "Digits <only>",
    },
  },
  generate: {
    schema: "ApiKeySecret",
    databaseTable: "api_keys",
    context: "ApiKeyVault",
    http_controller: "ApiKeyVaultController",
    component: "ApiKeyVaultPanel",
    test: true,
  },
};


/*
                        *** PRIMITIVES ***
*/
`

func project(t *testing.T) appdata.AppData {
	t.Helper()
	root := t.TempDir()
	a := appdata.FromSnake("my_app", root, "postgres")
	for _, d := range []string{filepath.Join(a.AppDir, "my_app_web"), a.LibDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return a
}

func read(t *testing.T, content string) (Generator, error) {
	a := project(t)
	file := filepath.Join(t.TempDir(), ".secure_genfile_api_key.ts")
	_ = os.WriteFile(file, []byte(content), 0o644)
	return Read(file, a, true)
}

func TestReadTemplate(t *testing.T) {
	g, err := read(t, SecureGenfileTemplate(names.FromSingularSnake("api_key")))
	if err == nil || !strings.Contains(err.Error(), "auth_tags is required") {
		t.Fatalf("a new genfile has no auth_tags: %v", err)
	}
	_ = g
	g, err = read(t, strings.Replace(SecureGenfileTemplate(names.FromSingularSnake("api_key")), "auth_tags: [],", `auth_tags: ["admin"],`, 1))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(g.Fields, ",") != "secret" || g.Generate.HttpController != "ApiKeyVaultController" || !g.Generate.Test {
		t.Fatalf("unexpected %+v", g)
	}
	if got := jsPretty(g.Validation); got != "{\n  \"secret\": {\n    \"required\": true,\n    \"maxLength\": 4096\n  }\n}" {
		t.Fatalf("validation %q", got)
	}
}

func TestReadRules(t *testing.T) {
	g, err := read(t, genfileWithRules)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(g.AuthTags, "|") != "admin|billing:read" {
		t.Fatalf("tags %v", g.AuthTags)
	}
	if !strings.Contains(jsPretty(g.Validation), `"maxLength": 4096`) {
		t.Fatal("1.0 numbers print as JS prints them")
	}
	v := fieldValidation("pin_code", g.ruleMap("pin_code"))
	for _, want := range []string{`validate_length(:pin_code, min: 4, max: 65536)`, `Regex.compile!("^\\\\\\\\d+\#{x}$", "i")` /* getGenerator quadruples backslashes, as in TS */, `message: "Digits <only>"`} {
		if !strings.Contains(v, want) {
			t.Fatalf("missing %s in\n%s", want, v)
		}
	}
	if field, sample := sampleValue(g); field != "secret" || sample != "7" {
		t.Fatalf("sample %s %s", field, sample)
	}
	if !strings.Contains(authPlug(g.AuthTags), `[:admin, :"billing:read"]`) {
		t.Fatal(authPlug(g.AuthTags))
	}
}

func TestReadErrors(t *testing.T) {
	cases := map[string]string{
		"declare at least one field":   strings.Replace(genfileWithRules, "secret: string;\n    pin_code: string;", "", 1),
		"must be snake_case: PinCode":  strings.Replace(genfileWithRules, "pin_code: string;", "PinCode: string;", 1),
		"generate needs databaseTable": strings.Replace(genfileWithRules, `databaseTable: "api_keys",`, "", 1),
	}
	for want, content := range cases {
		if _, err := read(t, content); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want %q, got %v", want, err)
		}
	}
}

// Every template renders with the values the generators give it (a missing one panics).
func TestRenderAll(t *testing.T) {
	g, err := read(t, genfileWithRules)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{schema(g), migration(g), context(g), contextTest(g), kindController(g), ioController(g),
		ioControllerTest(g), stepUpController(g), requests(g), panel(g), registry(g.App, "api_key", contextModule(g)),
		devKeys(g.App), render("runtime_vault", appVars(g.App)), render("server_mjs", appVars(g.App))}
	for _, name := range []string{"token_store", "guard", "tokens", "cipher", "encrypted", "tokens_test", "cipher_test", "guard_test", "readme"} {
		out = append(out, render(name, appVars(g.App)))
	}
	if len(out) != 23 {
		t.Fatal(len(out))
	}
	if !strings.Contains(ioControllerTest(g), `"the server checks the genfile rules again"`) {
		t.Fatal("a patterned field gets the server rule test")
	}
	if strings.Count(devKeys(g.App), "token_seed") != 1 || strings.Contains(devKeys(g.App), "${key") {
		t.Fatal("dev keys")
	}
}

func TestKinds(t *testing.T) {
	a := project(t)
	dir := kindsDir(a)
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "bank_account.ex"), []byte("defmodule MyApp.BankAccountVault do\nend\n"), 0o644)
	got := kinds(a, "api_key", "MyApp.ApiKeyVault")
	if len(got) != 2 || got[0][0] != "api_key" || got[1][1] != "MyApp.BankAccountVault" {
		t.Fatalf("kinds %v", got)
	}
}

func TestRouterInjections(t *testing.T) {
	router := "  pipeline :api do\n    plug(:accepts, [\"json\"])\n  end\n\n  scope \"/api\", MyAppWeb do\n    pipe_through(:api)\n  end\n"
	a := project(t)
	g := Generator{App: a, Name: names.FromSingularSnake("api_key"), Generate: Generate{HttpController: "ApiKeyVaultController"}}
	out := router
	for _, fi := range []fileInjection{kindRoutesInjection(g), vaultScopeInjection(g), stepUpInjection(g)} {
		out = fi.injection.Fn(out)
	}
	again := out
	for _, fi := range []fileInjection{kindRoutesInjection(g), vaultScopeInjection(g), stepUpInjection(g)} {
		again = fi.injection.Fn(again)
	}
	if again != out {
		t.Fatal("router injections are idempotent")
	}
	step, kind := strings.Index(out, "VaultStepUpController, :status"), strings.Index(out, `get "/api_key_vault"`)
	if step < 0 || kind < 0 || step > kind || !strings.Contains(out, "scope \"/vault_api\", MyAppWeb do") {
		t.Fatalf("router\n%s", out)
	}
	app := "    children = [\n      MyApp.Repo,\n    ]"
	if got := withChild("MyApp.Vault.TokenStore.Keeper")(app); !strings.Contains(got, "[\n      MyApp.Vault.TokenStore.Keeper,\n      MyApp.Repo") {
		t.Fatal(got)
	}
}

func TestApiRequestBase(t *testing.T) {
	imports, constants, base := apiRequestBase("billing", "../index")
	if imports != `import { Request, withSlash } from "../index";` || base != "baseUrl, " ||
		constants != "\nconst apiUrl = (import.meta as any).env[\"VITE_UI_BILLING_URL\"];\nconst baseUrl = apiUrl ? `${withSlash(apiUrl)}api/` : undefined;\n" {
		t.Fatalf("%q %q %q", imports, constants, base)
	}
}
