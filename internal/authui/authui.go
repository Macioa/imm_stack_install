// Package authui ports injectors/add_auth/add_auth_ui_wiring.ts, shared by -add_auth and -add_ui.
package authui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/snapshot"
)

// HasAuthUI: add_auth generates the UserMenu into the shared TypeScript lib.
func HasAuthUI(a appdata.AppData) bool {
	_, err := os.Stat(filepath.Join(a.TypescriptDir, "components/UserMenu.tsx"))
	return err == nil
}

func injectOnce(file, marker string, injections []fsgen.Injection, caller string) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if strings.Contains(string(raw), marker) {
		return nil
	}
	_, err = fsgen.Inject(file, injections, fsgen.InjectOpts{Caller: caller})
	return err
}

func uiStore(uiDir string) error {
	return injectOnce(filepath.Join(uiDir, "src/store/index.tsx"), "UserStore: UserReducer", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `import type \{ RequestsStoreState \} from "@requests\/index";`, Content: "\nimport { UserReducer } from \"@state/User\";\nimport type { UserStoreState } from \"@state/User\";\nimport { connectAuth } from \"@requests/User\";"},
		{Kind: fsgen.After, Pattern: `requestsStore: RequestsStoreState;`, Content: "\n  UserStore: UserStoreState;"},
		{Kind: fsgen.After, Pattern: `requestsStore: requestReducer,`, Content: "\n    UserStore: UserReducer,"},
		{Kind: fsgen.Replace, Fn: connectStoreAuth},
	}, "add_auth_ui_store")
}

var storeExportRe = fsgen.MustRe(`\nexport \{ (\w+Store) \};`, "")

// connectStoreAuth: the access token lives in the store only; boot trades the refresh cookie for one.
func connectStoreAuth(c string) string {
	return fsgen.JSReplace(storeExportRe, "", c, "\n// The access token lives in this store only; boot trades the refresh cookie for one\nconnectAuth($1);\n\nexport { $1 };")
}

// AddToUI ports add_auth_to_ui for one UI or mobile app dir (apps/<app>_<ui>); port is the auth API port.
func AddToUI(uiDir string, a appdata.AppData, port ...int) error {
	for _, m := range a.MobileDirs {
		if m == uiDir {
			return addToMobile(uiDir, a, append(port, 0)[0])
		}
	}
	steps := []func() error{
		func() error { return uiStore(uiDir) },
		func() error { return uiApp(a) },
		func() error {
			return injectOnce(filepath.Join(uiDir, "src/main.tsx"), "v5-patch-for-react-19", []fsgen.Injection{
				{Kind: fsgen.After, Pattern: `import \{ createRoot \} from ['"]react-dom\/client['"];?`, Content: "\n// antd 5 static Modal/message need this to render under React 19.\nimport '@ant-design/v5-patch-for-react-19'"},
			}, "add_auth_ui_main")
		},
		func() error { return fakeAuthServer(uiDir, a) },
	}
	for _, s := range steps {
		if err := s(); err != nil {
			return err
		}
	}
	return nil
}

// uiApp: the UserMenu on the shared Home page every UI renders; added once.
func uiApp(a appdata.AppData) error {
	return injectOnce(filepath.Join(a.TypescriptDir, "components/Home.tsx"), "<UserMenu", []fsgen.Injection{
		{Kind: fsgen.After, Pattern: `import ['"]\.\/Home\.css['"];?`, Content: "\nimport { lazy, Suspense } from \"react\";\n\n// The account menu brings antd and the auth dialogs; load it after first paint\nconst UserMenu = lazy(() => import(\"./UserMenu\").then(({ UserMenu }) => ({ default: UserMenu })));"},
		{Kind: fsgen.After, Pattern: `const Home = \(\) => \(\s*<>`, Content: "\n    <Suspense fallback={<span className=\"user-menu user-menu-placeholder\" />}>\n      <UserMenu />\n    </Suspense>"},
	}, "add_auth_ui_app")
}

// fakeAuthServer writes src/test/fakeAuthServer.tsx from the cached add_auth output (its content
// depends only on the app name).
func fakeAuthServer(uiDir string, a appdata.AppData) error {
	m, err := snapshot.ReadManifest()
	if err != nil {
		return err
	}
	root, files, err := snapshot.GenFiles(a.Database, "add_auth")
	if err != nil {
		return err
	}
	for _, f := range files {
		if strings.HasSuffix(f, "/src/test/fakeAuthServer.tsx") {
			dest := filepath.Join(uiDir, "src/test/fakeAuthServer.tsx")
			if err := snapshot.CopyFile(filepath.Join(root, f), dest, snapshot.Replacer(m, a.AppNameSnake, a.UmbrellaDir)); err != nil {
				return err
			}
			fsgen.Track(dest, "add_auth_fake_auth_server")
			return nil
		}
	}
	return nil
}
