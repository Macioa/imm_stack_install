package mobile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

func testApp() appdata.AppData {
	umb := filepath.Join("x", "my_app_umbrella")
	apps := filepath.Join(umb, "apps")
	return appdata.AppData{AppNameSnake: "my_app", AppNameCamel: "MyApp", AppDir: apps, UmbrellaDir: umb,
		TypescriptDir: filepath.Join(apps, "my_app", "lib", "typescript")}
}

func TestMobileName(t *testing.T) {
	for in, want := range map[string]string{"": "mobile", "mobile": "mobile", "driver": "driver_mobile", "Driver-App": "driver_app_mobile", "x_mobile": "x_mobile"} {
		if got := MobileName(in); got != want {
			t.Errorf("MobileName(%q) = %q, want %q", in, got, want)
		}
	}
	n := Names(testApp(), "driver")
	if n.App != "my_app_driver_mobile" || n.AppID != "com.my_app.driver_mobile" {
		t.Fatalf("%+v", n)
	}
}

func TestFiles(t *testing.T) {
	a := testApp()
	files := mobileFiles(a, Names(a, ""))
	if len(files) != 9 || len(sharedMobileFiles(a)) != 3 {
		t.Fatalf("%d files", len(files))
	}
	if env := files[5].content; files[5].name != ".env" || !strings.HasSuffix(env, "# Keep in step with THEME in config/config.exs: default, business_slate, schoolyard_chalk, neo_brutalism, frosted_glass, eink_swiss, cozy_clay\nEXPO_PUBLIC_UI_THEME=default\n") {
		t.Errorf("%q", env)
	}
	if got := connectStoreAuth("x\nexport { MyAppStore };\n"); got != "x\nconnectAuth(MyAppStore);\n\nexport { MyAppStore };\n" {
		t.Errorf("%q", got)
	}
	byName := map[string]string{}
	for _, f := range files {
		byName[f.name] = f.content
	}
	if !strings.Contains(byName["metro.config.js"], "const activeThemeFile = path.join(appsDir, \"my_app\", \"lib\", \"typescript\", \"theme\", `${theme}.ts`);") {
		t.Error(byName["metro.config.js"])
	}
	if !strings.Contains(byName["tsconfig.json"], `"@utils/*": [`+"\n"+`        "../my_app/lib/typescript/utils/*"`) {
		t.Error(byName["tsconfig.json"])
	}
	if !strings.Contains(byName["App.tsx"], "MyAppStore") || !strings.HasPrefix(byName["package.json"], "{\n  \"name\": \"my_app_mobile\",\n  \"private\": true,") {
		t.Error("app/package")
	}
	if !strings.Contains(byName["app.json"], `"bundleIdentifier": "com.my_app.mobile"`) {
		t.Error(byName["app.json"])
	}
}

func TestKeysFile(t *testing.T) {
	n := Names(testApp(), "")
	got := keysFile("my_app", "prod", n.Name, n.App+" signing", mobileKeyGroups(n))
	if !strings.Contains(got, "# Read by MyApp.Settings when the app starts, and named <GROUP>_<KEY> (email: [api_key: \"\"] is\n") ||
		!strings.Contains(got, "config :my_app, :keys,\n  mobile: [\n    # Android release signing.") ||
		!strings.Contains(got, "    mobile_android: [\n      keystore_base64: \"\",\n") || !strings.HasSuffix(got, "      key_password: \"\"\n    ]\n  ]\n") {
		t.Error(got)
	}
}

func TestWithMobile(t *testing.T) {
	n := Names(testApp(), "")
	in := "{\n  \"name\": \"apps\",\n  \"scripts\": {\n    \"dev\": \"x\"\n  },\n  \"dependencies\": {\n    \"react\": \"19.0.0\"\n  }\n}"
	got := withMobile(n, Deps{"expo": "~58.0.0", "react": "19.1.0", "react-native": "0.83.0"}, Deps{"react-native-web": "^0.21.0"})(in)
	want := "{\n  \"name\": \"apps\",\n  \"scripts\": {\n    \"dev\": \"x\",\n    \"start:mobile\": \"cd my_app_mobile && expo start\",\n    \"android:mobile\": \"cd my_app_mobile && expo start --android\",\n    \"export:mobile\": \"cd my_app_mobile && expo export --platform web\",\n    \"typecheck:mobile\": \"cd my_app_mobile && tsc --noEmit\"\n  },\n  \"dependencies\": {\n    \"react\": \"19.1.0\",\n    \"expo\": \"~58.0.0\",\n    \"react-native\": \"0.83.0\",\n    \"react-native-web\": \"^0.21.0\",\n    \"@expo/metro-runtime\": \"*\",\n    \"react-dom\": \"19.1.0\"\n  }\n}"
	if got != want {
		t.Errorf("got\n%s", got)
	}
}

func TestIgnoresAndCors(t *testing.T) {
	if got := withMobileIgnores("node_modules\n**/.expo\n\n"); got != "node_modules\n**/.expo\napps/*/android\napps/*/ios\n" {
		t.Errorf("%q", got)
	}
	same := "a\n**/.expo\napps/*/android\napps/*/ios\n"
	if withMobileIgnores(same) != same {
		t.Error("rerun changed ignores")
	}
	gen := "x\n" + devCorsConfig("my_app", false) + "\n"
	if got := withExpoOrigin("my_app")(gen); !strings.Contains(got, "4300, 8081 | Enum") {
		t.Error(got)
	}
	if got := withExpoOrigin("my_app")("port <- [4000, 4200 | x]"); got != "port <- [4000, 4200, 8081 | x]" {
		t.Error(got)
	}
	if got := withExpoOrigin("my_app")("port <- [4000, 4200,\n 4300 | x]"); got != "port <- [4000, 4200,\n 4300, 8081 | x]" {
		t.Error(got)
	}
}

// testdata/keys_header.golden holds what keysHeader (generators/init_configs/gen_keys.ts) renders.
func TestKeysHeaderMatchesTS(t *testing.T) {
	raw, err := os.ReadFile("testdata/keys_header.golden")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keysHeader("my_app", "prod", "my_app_mobile signing"), strings.ReplaceAll(string(raw), "\r\n", "\n"); got != want {
		t.Errorf(" got %q\nwant %q", got, want)
	}
}
