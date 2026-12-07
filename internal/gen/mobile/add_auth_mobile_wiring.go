package mobile

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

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

// addAuthUiStore ports add_auth_ui_store (add_auth_ui_wiring.ts): the shared User slice.
func addAuthUiStore(dir string) (string, error) {
	return injectOnce(filepath.Join(dir, "src/store/index.tsx"), "UserStore: UserReducer", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `import type \{ RequestsStoreState \} from "@requests\/index";`, Content: "\nimport { UserReducer } from \"@state/User\";\nimport type { UserStoreState } from \"@state/User\";"},
		{Kind: fsgen.After, Pattern: `requestsStore: RequestsStoreState;`, Content: "\n  UserStore: UserStoreState;"},
		{Kind: fsgen.After, Pattern: `requestsStore: requestReducer,`, Content: "\n    UserStore: UserReducer,"},
	}, "add_auth_ui_store")
}

func addAuthMobileSignIn(dir string) (string, error) {
	return fsgen.Generate(filepath.Join(dir, "src", "components"), "SignIn.tsx", render("sign_in_tsx", nil), "add_auth_mobile_sign_in")
}

func addAuthMobileApp(dir string) (string, error) {
	return injectOnce(filepath.Join(dir, "src/App.tsx"), "<SignIn", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `import \{ Panel \} from "\.\/components\/Panel";`, Content: "\nimport { SignIn } from \"./components/SignIn\";"},
		{Kind: fsgen.After, Pattern: `<Connection \/>\s*<\/Panel>`, Content: "\n          <Panel title=\"Account\">\n            <SignIn />\n          </Panel>"},
	}, "add_auth_mobile_app")
}

func addAuthMobileEnv(dir string, apiPort int) error {
	if apiPort == 0 {
		apiPort = 4001
	}
	if _, err := injectOnce(filepath.Join(dir, "babel_import_meta_env.js"), "VITE_UI_AUTH_URL", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `VITE_UI_SOCKET_URL: process\.env\.EXPO_PUBLIC_SOCKET_URL,`, Content: "\n  VITE_UI_AUTH_URL: process.env.EXPO_PUBLIC_AUTH_URL,"},
	}, "add_auth_mobile_env"); err != nil {
		return err
	}
	_, err := injectOnce(filepath.Join(dir, ".env"), "EXPO_PUBLIC_AUTH_URL", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `EXPO_PUBLIC_SOCKET_URL=.*`, Content: "\nEXPO_PUBLIC_AUTH_URL=http://10.0.2.2:" + strconv.Itoa(apiPort) + "/"},
	}, "add_auth_mobile_env")
	return err
}

// AddAuthToMobile ports add_auth_to_mobile (the MobileDirs branch of add_auth_to_ui).
// apiPort 0 means the TS default, 4001.
func AddAuthToMobile(dir string, apiPort int) error {
	if _, err := addAuthUiStore(dir); err != nil {
		return err
	}
	if _, err := addAuthMobileSignIn(dir); err != nil {
		return err
	}
	if _, err := addAuthMobileApp(dir); err != nil {
		return err
	}
	return addAuthMobileEnv(dir, apiPort)
}
