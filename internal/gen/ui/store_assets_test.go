package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

const storeWithAssets = `import type { RequestsStoreState } from "@requests/index";
import { connectAssetStream } from "@requests/assetStream";
import { assetStreamReducer } from "@state/assetStream";
import type { AssetView } from "@state/assetStream";

type MyAppState = {
  requestsStore: RequestsStoreState;
  assetStream: AssetView;
};

    requestsStore: requestReducer,
    assetStream: assetStreamReducer,
  }),

connectAssetStream(MyAppStore);

export { MyAppStore };
`

const storePlain = `import type { RequestsStoreState } from "@requests/index";

type MyAppState = {
  requestsStore: RequestsStoreState;
};

    requestsStore: requestReducer,
  }),

export { MyAppStore };
`

// A project made before AssetStream gets the store without its imports, state, reducer and connection.
func TestStoreWithoutAssets(t *testing.T) {
	a := appdata.AppData{AppDir: t.TempDir(), AppNameSnake: "my_app"}
	file := filepath.Join(a.AppDir, uiApp(a, "admin_ui"), "src", "store", "index.tsx")
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	_ = os.WriteFile(file, []byte(storeWithAssets), 0o644)
	if err := storeWithoutAssets(a, "admin_ui"); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(file); string(raw) != storePlain {
		t.Fatalf("got\n%s", raw)
	}
}
