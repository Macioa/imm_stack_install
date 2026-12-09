package mobile

import (
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/ojson"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// SharedTsAliases ports SHARED_TS_ALIASES (utils/shared_typescript.ts).
var SharedTsAliases = []string{"utils", "state", "requests", "components"}

// sharedTsSegments: the shared lib/typescript folder from apps/, as path segments.
func sharedTsSegments(a appdata.AppData) []string {
	rel, _ := filepath.Rel(a.AppDir, a.TypescriptDir)
	return strings.Split(filepath.ToSlash(rel), "/")
}

func sharedTsPath(a appdata.AppData) string { return strings.Join(sharedTsSegments(a), "/") }

// obj builds an ordered JSON object from key, value pairs (JSON.stringify keeps insertion order).
func obj(kv ...any) ojson.Object {
	o := ojson.Object{}
	for i := 0; i < len(kv); i += 2 {
		o.SetRaw(kv[i].(string), kv[i+1])
	}
	return o
}

func packageJson(n MobileNames) string {
	return string(obj("name", n.App, "private", true, "version", "1.0.0", "main", "index.ts",
		"scripts", obj("start", "expo start", "android", "expo start --android", "ios", "expo start --ios",
			"web", "expo start --web", "export:web", "expo export --platform web", "typecheck", "tsc --noEmit"),
	).Marshal()) + "\n"
}

func appJson(n MobileNames) string {
	return string(obj("expo", obj(
		"name", n.App, "slug", n.App, "version", "1.0.0", "orientation", "portrait",
		"icon", "./assets/icon.png", "userInterfaceStyle", "light",
		"ios", obj("supportsTablet", true, "bundleIdentifier", n.AppID),
		"android", obj("package", n.AppID,
			"adaptiveIcon", obj("backgroundColor", "#E6F4FE",
				"foregroundImage", "./assets/android-icon-foreground.png",
				"backgroundImage", "./assets/android-icon-background.png",
				"monochromeImage", "./assets/android-icon-monochrome.png"),
			"predictiveBackGestureEnabled", false),
		"web", obj("bundler", "metro", "favicon", "./assets/favicon.png"),
	)).Marshal()) + "\n"
}

func quotedTsSegments(a appdata.AppData) string {
	q := []string{}
	for _, s := range sharedTsSegments(a) {
		q = append(q, `"`+s+`"`)
	}
	return strings.Join(q, ", ")
}

func tsconfig(a appdata.AppData) string {
	paths := ojson.Object{}
	for _, dir := range SharedTsAliases {
		paths.SetRaw("@"+dir+"/*", []any{"../" + sharedTsPath(a) + "/" + dir + "/*"})
	}
	return string(obj("extends", "expo/tsconfig.base",
		"compilerOptions", obj("strict", true, "skipLibCheck", true, "paths", paths),
		"include", []any{"**/*.ts", "**/*.tsx", "expo-env.d.ts"},
	).Marshal()) + "\n"
}

type mobileFile struct{ dir, name, content string }

// appTsxVars: App.tsx's module name carries the app folder (@module my_app_mobile/App).
func appTsxVars(a appdata.AppData, n MobileNames) tmpl.Vars {
	v := tmpl.FromApp(a)
	v["app"] = n.App
	return v
}

func mobileFiles(a appdata.AppData, n MobileNames) []mobileFile {
	d := n.Dir
	return []mobileFile{
		{d, "package.json", packageJson(n)},
		{d, "index.ts", render("index_ts", nil)},
		{d, "app.json", appJson(n)},
		{d, "metro.config.js", render("metro_config", tmpl.Vars{"quotedTsSegments(appData)": quotedTsSegments(a)})},
		{d, "babel.config.js", render("babel_config", nil)},
		{d, "babel_import_meta_env.js", render("babel_import_meta_env", nil)},
		{d, ".env", render("dot_env", nil)},
		{d, "tsconfig.json", tsconfig(a)},
		{d, ".gitignore", render("gitignore", nil)},
		{filepath.Join(d, "src"), "App.tsx", render("app_tsx", appTsxVars(a, n))},
		{filepath.Join(d, "src", "components"), "Panel.tsx", render("panel_tsx", nil)},
	}
}

// GenMobileApp ports gen_mobile_app: every file of the app but its store and its assets.
func GenMobileApp(a appdata.AppData, n MobileNames) ([]string, error) {
	out := []string{}
	for _, f := range mobileFiles(a, n) {
		file, err := fsgen.Generate(f.dir, f.name, f.content, "gen_mobile_app")
		if err != nil {
			return out, err
		}
		out = append(out, file)
	}
	return out, nil
}

// GenStore ports generators/init_react/gen_store.ts for apps/<app>_<uiName>.
func GenStore(a appdata.AppData, uiName string) (string, error) {
	dir := filepath.Join(a.AppDir, a.AppNameSnake+"_"+uiName, "src", "store")
	return fsgen.Generate(dir, "index.tsx", render("store", tmpl.FromApp(a)), "gen_store")
}
