package mobile

import (
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/ojson"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// DefaultTheme and ThemeNames port DEFAULT_THEME and THEME_NAMES
// (generators/gen_react/theme/gen_theme.ts: the keys of THEMES in theme_data.ts, in order).
const DefaultTheme = "default"

var ThemeNames = []string{"default", "business_slate", "schoolyard_chalk", "neo_brutalism", "frosted_glass", "eink_swiss", "cozy_clay"}

// SharedTsAliases ports SHARED_TS_ALIASES (utils/shared_typescript.ts).
var SharedTsAliases = []string{"utils", "state", "requests", "components", "theme"}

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
	paths.SetRaw("@theme/active", []any{"../" + sharedTsPath(a) + "/theme/" + DefaultTheme + ".ts"})
	for _, dir := range SharedTsAliases {
		paths.SetRaw("@"+dir+"/*", []any{"../" + sharedTsPath(a) + "/" + dir + "/*"})
	}
	return string(obj("extends", "expo/tsconfig.base",
		// Shared lib files with a .native sibling type-check as the version Metro bundles
		"compilerOptions", obj("strict", true, "skipLibCheck", true, "paths", paths, "moduleSuffixes", []any{".native", ""}),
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
		{d, "metro.config.js", render("metro_config", tmpl.Vars{"quotedTsSegments(appData)": quotedTsSegments(a), "DEFAULT_THEME": DefaultTheme})},
		{d, "babel.config.js", render("babel_config", nil)},
		{d, ".env", render("dot_env", tmpl.Vars{`THEME_NAMES.join(", ")`: strings.Join(ThemeNames, ", "), "DEFAULT_THEME": DefaultTheme})},
		{d, "tsconfig.json", tsconfig(a)},
		{d, ".gitignore", render("gitignore", nil)},
		{filepath.Join(d, "src"), "App.tsx", render("app_tsx", appTsxVars(a, n))},
	}
}

// sharedMobileFiles: shared by every mobile app, the Babel plugin in apps/, the main screen and
// its panel in lib/typescript, kept when there.
func sharedMobileFiles(a appdata.AppData) []mobileFile {
	return []mobileFile{
		{a.AppDir, "babel_import_meta_env.js", render("babel_import_meta_env", nil)},
		{filepath.Join(a.TypescriptDir, "components", "mobile"), "Panel.tsx", render("panel_tsx", nil)},
		{filepath.Join(a.TypescriptDir, "components"), "Home.native.tsx", render("home_native_tsx", nil)},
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
	for _, f := range sharedMobileFiles(a) {
		file, err := fsgen.GenerateOnce(f.dir, f.name, f.content, "gen_mobile_app")
		if err != nil {
			return out, err
		}
		if file != "" {
			out = append(out, file)
		}
	}
	return out, nil
}

// GenStore ports generators/init_react/gen_store.ts for apps/<app>_<uiName>.
func GenStore(a appdata.AppData, uiName string) (string, error) {
	dir := filepath.Join(a.AppDir, a.AppNameSnake+"_"+uiName, "src", "store")
	v := tmpl.FromApp(a)
	v["uiName"] = uiName
	return fsgen.Generate(dir, "index.tsx", render("store", v), "gen_store")
}
