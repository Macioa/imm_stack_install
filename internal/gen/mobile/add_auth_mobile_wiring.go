package mobile

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
)

// injectOnce ports inject_once: a file already holding marker is left as it is.
func injectOnce(file, marker string, injections []fsgen.Injection, caller string) (string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	if strings.Contains(string(raw), marker) {
		return file, nil
	}
	return fsgen.Inject(file, injections, fsgen.InjectOpts{Caller: caller})
}

// addAuthUiStore ports add_auth_ui_store (add_auth_ui_wiring.ts): the shared User slice, and
// the store connected to auth.
func addAuthUiStore(dir string) (string, error) {
	return injectOnce(filepath.Join(dir, "src/store/index.tsx"), "UserStore: UserReducer", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `import type \{ RequestsStoreState \} from "@requests\/index";`, Content: "\nimport { UserReducer } from \"@state/User\";\nimport type { UserStoreState } from \"@state/User\";\nimport { connectAuth } from \"@requests/User\";"},
		{Kind: fsgen.After, Pattern: `requestsStore: RequestsStoreState;`, Content: "\n  UserStore: UserStoreState;"},
		{Kind: fsgen.After, Pattern: `requestsStore: requestReducer,`, Content: "\n    UserStore: UserReducer,"},
		{Kind: fsgen.Replace, Fn: connectStoreAuth},
	}, "add_auth_ui_store")
}

var storeExport = fsgen.MustRe(`\nexport \{ (\w+Store) \};`, "")

// connectStoreAuth ports connectStoreAuth: the access token lives in the store only; boot trades
// the refresh cookie for one.
func connectStoreAuth(content string) string {
	return fsgen.JSReplace(storeExport, "", content, "\n// The access token lives in this store only; boot trades the refresh cookie for one\nconnectAuth($1);\n\nexport { $1 };")
}

// addAuthMobileSignIn: one copy in lib/typescript for every mobile app; kept when there.
func addAuthMobileSignIn(a appdata.AppData) (string, error) {
	return fsgen.GenerateOnce(filepath.Join(a.TypescriptDir, "components", "mobile"), "SignIn.tsx", render("sign_in_tsx", nil), "add_auth_mobile_sign_in")
}

// addAuthMobileApp: the Account panel under Status on the shared main screen every mobile app
// renders; added once.
func addAuthMobileApp(a appdata.AppData) (string, error) {
	return injectOnce(filepath.Join(a.TypescriptDir, "components/Home.native.tsx"), "<SignIn", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `import \{ Panel \} from "\.\/mobile\/Panel";`, Content: "\nimport { SignIn } from \"./mobile/SignIn\";"},
		{Kind: fsgen.After, Pattern: `<Connection \/>\s*<\/Panel>`, Content: "\n      <Panel title=\"Account\">\n        <SignIn />\n      </Panel>"},
	}, "add_auth_mobile_app")
}

// addAuthMobileEnv: the shared requests read VITE_UI_AUTH_URL; Metro inlines it from
// EXPO_PUBLIC_AUTH_URL. The Babel plugin is the one copy in apps/.
func addAuthMobileEnv(a appdata.AppData, dir string, apiPort int) error {
	if apiPort == 0 {
		apiPort = 4001
	}
	if _, err := injectOnce(filepath.Join(a.AppDir, "babel_import_meta_env.js"), "VITE_UI_AUTH_URL", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `VITE_UI_SOCKET_URL: process\.env\.EXPO_PUBLIC_SOCKET_URL,`, Content: "\n  VITE_UI_AUTH_URL: process.env.EXPO_PUBLIC_AUTH_URL,"},
	}, "add_auth_mobile_env"); err != nil {
		return err
	}
	_, err := injectOnce(filepath.Join(dir, ".env"), "EXPO_PUBLIC_AUTH_URL", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `EXPO_PUBLIC_SOCKET_URL=.*`, Content: "\nEXPO_PUBLIC_AUTH_URL=http://10.0.2.2:" + strconv.Itoa(apiPort) + "/"},
	}, "add_auth_mobile_env")
	return err
}

// AddAuthToMobile ports add_auth_to_mobile (the MobileDirs branch of add_auth_to_ui) for the
// mobile app in dir. apiPort 0 means the TS default, 4001.
func AddAuthToMobile(a appdata.AppData, dir string, apiPort int) error {
	if _, err := addAuthUiStore(dir); err != nil {
		return err
	}
	if _, err := addAuthMobileSignIn(a); err != nil {
		return err
	}
	if _, err := addAuthMobileApp(a); err != nil {
		return err
	}
	return addAuthMobileEnv(a, dir, apiPort)
}
