package authui

// Ports injectors/add_auth/add_auth_mobile_wiring.ts and the mobile parts of add_auth_ui_wiring.ts.

import (
	"embed"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

//go:embed templates/*.tmpl
var templates embed.FS

var uiAuthRe = regexp.MustCompile(`<UserMenu|<SignIn`)

// UiHasAuth: a UI already wired for auth renders the UserMenu (or a mobile app the SignIn panel) in its App.
func UiHasAuth(uiDir string) bool {
	raw, err := os.ReadFile(filepath.Join(uiDir, "src/App.tsx"))
	return err == nil && uiAuthRe.Match(raw)
}

func mobileSignIn(dir string) error {
	raw, err := templates.ReadFile("templates/sign_in.tsx.tmpl")
	if err != nil {
		return err
	}
	_, err = fsgen.Generate(filepath.Join(dir, "src", "components"), "SignIn.tsx", tmpl.Must(string(raw), tmpl.Vars{}), "add_auth_mobile_sign_in")
	return err
}

// mobileApp: the Account panel under Status on the app's main screen.
func mobileApp(dir string) error {
	return injectOnce(filepath.Join(dir, "src/App.tsx"), "<SignIn", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `import \{ Panel \} from "\.\/components\/Panel";`, Content: "\nimport { SignIn } from \"./components/SignIn\";"},
		{Kind: fsgen.After, Pattern: `<Connection \/>\s*<\/Panel>`, Content: "\n          <Panel title=\"Account\">\n            <SignIn />\n          </Panel>"},
	}, "add_auth_mobile_app")
}

// mobileEnv: the shared requests read VITE_UI_AUTH_URL; Metro inlines it from EXPO_PUBLIC_AUTH_URL.
func mobileEnv(dir string, port int) error {
	if port == 0 {
		port = 4001
	}
	if err := injectOnce(filepath.Join(dir, "babel_import_meta_env.js"), "VITE_UI_AUTH_URL", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `VITE_UI_SOCKET_URL: process\.env\.EXPO_PUBLIC_SOCKET_URL,`, Content: "\n  VITE_UI_AUTH_URL: process.env.EXPO_PUBLIC_AUTH_URL,"},
	}, "add_auth_mobile_env"); err != nil {
		return err
	}
	return injectOnce(filepath.Join(dir, ".env"), "EXPO_PUBLIC_AUTH_URL", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `EXPO_PUBLIC_SOCKET_URL=.*`, Content: "\nEXPO_PUBLIC_AUTH_URL=http://10.0.2.2:" + strconv.Itoa(port) + "/"},
	}, "add_auth_mobile_env")
}

// addToMobile: a mobile app shares the UIs' store setup, but signs in through a React Native panel.
func addToMobile(dir string, port int) error {
	for _, s := range []func() error{
		func() error { return uiStore(dir) },
		func() error { return mobileSignIn(dir) },
		func() error { return mobileApp(dir) },
		func() error { return mobileEnv(dir, port) },
	} {
		if err := s(); err != nil {
			return err
		}
	}
	return nil
}
