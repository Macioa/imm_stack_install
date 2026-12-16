package authui

// Ports injectors/add_auth/add_auth_mobile_wiring.ts and the mobile parts of add_auth_ui_wiring.ts.

import (
	"embed"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

//go:embed templates/*.tmpl
var templates embed.FS

var uiAuthRe = regexp.MustCompile(`connectAuth\(`)

// UiHasAuth: a UI or mobile app already wired for auth connects its own store to it (uiStore);
// the UserMenu and SignIn live on the shared Home pages, so they can't tell one app from another.
func UiHasAuth(uiDir string) bool {
	raw, err := os.ReadFile(filepath.Join(uiDir, "src/store/index.tsx"))
	return err == nil && uiAuthRe.Match(raw)
}

// mobileSignIn: one copy in lib/typescript for every mobile app; kept when there.
func mobileSignIn(a appdata.AppData) error {
	raw, err := templates.ReadFile("templates/sign_in.tsx.tmpl")
	if err != nil {
		return err
	}
	_, err = fsgen.GenerateOnce(filepath.Join(a.TypescriptDir, "components", "mobile"), "SignIn.tsx", tmpl.Must(string(raw), tmpl.Vars{}), "add_auth_mobile_sign_in")
	return err
}

// mobileApp: the Account panel under Status on the shared main screen every mobile app renders; added once.
func mobileApp(a appdata.AppData) error {
	return injectOnce(filepath.Join(a.TypescriptDir, "components/Home.native.tsx"), "<SignIn", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `import \{ Panel \} from "\.\/mobile\/Panel";`, Content: "\nimport { SignIn } from \"./mobile/SignIn\";"},
		{Kind: fsgen.After, Pattern: `<Connection \/>\s*<\/Panel>`, Content: "\n      <Panel title=\"Account\">\n        <SignIn />\n      </Panel>"},
	}, "add_auth_mobile_app")
}

// mobileEnv: the shared requests read VITE_UI_AUTH_URL; Metro inlines it from EXPO_PUBLIC_AUTH_URL.
func mobileEnv(dir string, a appdata.AppData, port int) error {
	if port == 0 {
		port = 4001
	}
	if err := injectOnce(filepath.Join(a.AppDir, "babel_import_meta_env.js"), "VITE_UI_AUTH_URL", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `VITE_UI_SOCKET_URL: process\.env\.EXPO_PUBLIC_SOCKET_URL,`, Content: "\n  VITE_UI_AUTH_URL: process.env.EXPO_PUBLIC_AUTH_URL,"},
	}, "add_auth_mobile_env"); err != nil {
		return err
	}
	return injectOnce(filepath.Join(dir, ".env"), "EXPO_PUBLIC_AUTH_URL", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `EXPO_PUBLIC_SOCKET_URL=.*`, Content: "\nEXPO_PUBLIC_AUTH_URL=http://10.0.2.2:" + strconv.Itoa(port) + "/"},
	}, "add_auth_mobile_env")
}

// addToMobile: a mobile app shares the UIs' store setup, but signs in through a React Native panel.
func addToMobile(dir string, a appdata.AppData, port int) error {
	for _, s := range []func() error{
		func() error { return uiStore(dir) },
		func() error { return mobileSignIn(a) },
		func() error { return mobileApp(a) },
		func() error { return mobileEnv(dir, a, port) },
	} {
		if err := s(); err != nil {
			return err
		}
	}
	return nil
}
