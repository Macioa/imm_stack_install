package mobile

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/ojson"
)

// ExpoPort ports EXPO_PORT (utils/cors.ts).
const ExpoPort = 8081

// devCorsConfig ports utils/cors.ts.
func devCorsConfig(app string, mobile bool) string {
	expo := ""
	if mobile {
		expo = ", " + strconv.Itoa(ExpoPort)
	}
	return "config :" + app + ", CORSPlug,\n  origin: for(host <- [\"localhost\", \"127.0.0.1\"], port <- Enum.uniq([String.to_integer(System.get_env(\"PORT\", \"4000\")), 4000, 4100, 4200" +
		expo + " | Enum.to_list(5173..5183)]), do: \"http://#{host}:#{port}\")"
}

type Deps = map[string]string

// expoDeps: the packages create-expo-app chose, then react-native-web and the web runtime at
// the versions the SDK bundles. Unknown versions are left out, in the TS key order.
func expoDeps(scaffold, bundled, current Deps) ojson.Object {
	or := func(vs ...string) string {
		for _, v := range vs {
			if v != "" {
				return v
			}
		}
		return ""
	}
	pairs := [][2]string{
		{"expo", scaffold["expo"]},
		{"expo-status-bar", scaffold["expo-status-bar"]},
		{"react-native", scaffold["react-native"]},
		{"react-native-web", or(bundled["react-native-web"], current["react-native-web"], "*")},
		{"@expo/metro-runtime", or(bundled["@expo/metro-runtime"], current["@expo/metro-runtime"], "*")},
		{"react", scaffold["react"]},
		{"react-dom", or(bundled["react-dom"], scaffold["react"])},
	}
	out := ojson.Object{}
	for _, p := range pairs {
		if p[1] != "" {
			out.Set(p[0], p[1])
		}
	}
	return out
}

func mobileScripts(n MobileNames) [][2]string {
	return [][2]string{
		{"start:" + n.Name, "cd " + n.App + " && expo start"},
		{"android:" + n.Name, "cd " + n.App + " && expo start --android"},
		{"export:" + n.Name, "cd " + n.App + " && expo export --platform web"},
		{"typecheck:" + n.Name, "cd " + n.App + " && tsc --noEmit"},
	}
}

// StringMap flattens a JSON object of strings (dependencies).
func StringMap(o ojson.Object) Deps {
	out := Deps{}
	for _, kv := range o {
		if s, ok := kv.V.(string); ok {
			out[kv.K] = s
		}
	}
	return out
}

func readDeps(file, key string) Deps {
	raw, err := os.ReadFile(file)
	if err != nil {
		return Deps{}
	}
	o, err := ojson.Parse(raw)
	if err != nil {
		return Deps{}
	}
	if key == "" {
		return StringMap(o)
	}
	return StringMap(o.Obj(key))
}

// withMobile: existing keys keep their place, so a re-run leaves the file as it was.
func withMobile(n MobileNames, scaffold, bundled Deps) func(string) string {
	return func(content string) string {
		pkg, err := ojson.Parse([]byte(content))
		if err != nil {
			return content
		}
		scripts := pkg.Obj("scripts")
		for _, s := range mobileScripts(n) {
			scripts.Set(s[0], s[1])
		}
		deps := pkg.Obj("dependencies")
		for _, kv := range expoDeps(scaffold, bundled, StringMap(deps)) {
			deps.SetRaw(kv.K, kv.V)
		}
		pkg.SetRaw("scripts", scripts)
		pkg.SetRaw("dependencies", deps)
		return string(pkg.Marshal())
	}
}

// InjectMobilePackages ports inject_mobile_packages; scaffold is the package.json create-expo-app wrote.
func InjectMobilePackages(a appdata.AppData, n MobileNames, scaffold Deps) (string, error) {
	bundled := readDeps(filepath.Join(a.AppDir, "node_modules", "expo", "bundledNativeModules.json"), "")
	return fsgen.Inject(filepath.Join(a.AppDir, "package.json"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: withMobile(n, scaffold, bundled)},
	}, fsgen.InjectOpts{Caller: "inject_mobile_packages"})
}

var mobileIgnore = []string{"**/.expo", "apps/*/android", "apps/*/ios"}
var lineSplit = regexp.MustCompile(`\r?\n`)

func withMobileIgnores(content string) string {
	lines := lineSplit.Split(content, -1)
	missing := []string{}
	for _, want := range mobileIgnore {
		found := false
		for _, l := range lines {
			found = found || l == want
		}
		if !found {
			missing = append(missing, want)
		}
	}
	if len(missing) == 0 {
		return content
	}
	return strings.TrimRight(content, " \t\r\n") + "\n" + strings.Join(missing, "\n") + "\n"
}

// InjectMobileDockerignore ports inject_mobile_dockerignore.
func InjectMobileDockerignore(a appdata.AppData) (string, error) {
	return fsgen.Inject(filepath.Join(a.UmbrellaDir, ".dockerignore"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: withMobileIgnores},
	}, fsgen.InjectOpts{Caller: "inject_mobile_dockerignore"})
}

var port4200 = regexp.MustCompile(`(\b4200)(\s*\|)`)

func withExpoOrigin(app string) func(string) string {
	return func(content string) string {
		generated := devCorsConfig(app, false)
		if strings.Contains(content, strconv.Itoa(ExpoPort)) {
			return content
		}
		if strings.Contains(content, generated) {
			return strings.Replace(content, generated, devCorsConfig(app, true), 1)
		}
		loc := port4200.FindStringSubmatchIndex(content)
		if loc == nil {
			return content
		}
		return content[:loc[3]] + ", " + strconv.Itoa(ExpoPort) + content[loc[3]:]
	}
}

// InjectMobileCors ports inject_mobile_cors.
func InjectMobileCors(a appdata.AppData) (string, error) {
	return fsgen.Inject(filepath.Join(a.UmbrellaDir, "config", "dev", "config.exs"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: withExpoOrigin(a.AppNameSnake)},
	}, fsgen.InjectOpts{Caller: "inject_mobile_cors"})
}
