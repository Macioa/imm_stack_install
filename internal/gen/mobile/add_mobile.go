package mobile

import (
	"fmt"
	"github.com/Macioa/imm_stack_install/internal/gen/initdocker"
	"os"
	"path/filepath"
	"time"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/release"
	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/progress"
	"github.com/Macioa/imm_stack_install/internal/run"
)

// The Expo SDK every mobile app is made with: create-expo-app and its template, pinned together.
const (
	CreateExpoApp = "create-expo-app@5.0.0"
	ExpoTemplate  = "blank-typescript@sdk-58"
)

// Files the template brings that the project keeps elsewhere.
var templateFilesKeptElsewhere = []string{".claude", "AGENTS.md", "CLAUDE.md", "LICENSE", "App.tsx"}

// timed mirrors utils/profile.ts's [time] lines.
func timed(label string, fn func() error) error {
	t := time.Now()
	err := fn()
	fmt.Printf("  [time] %-28s %.1fs\n", label, time.Since(t).Seconds())
	return err
}

// pnpmInstallOnline is the tool's pnpm install against its own store, but online: the Expo
// packages are not in the main bundle's store (see CLAUDE.md, the planned mobile bundle).
func pnpmInstallOnline() string {
	return home.PnpmInstallOnline()
}

// installStep runs one download/install through the pinned toolchain with a progress bar.
func installStep(label, dir, command string) error {
	return timed(label, func() error {
		return progress.Step("  "+label, func() error {
			_, err := run.Shell(dir, command, run.Opts{Caller: "add_mobile"})
			return err
		})
	})
}

// scaffoldAssetsAndVersions: create-expo-app writes the assets and the SDK's package versions.
func scaffoldAssetsAndVersions(a appdata.AppData, n MobileNames) (Deps, error) {
	cmd := "npx --yes " + CreateExpoApp + " " + n.App + " --template " + ExpoTemplate + " --no-install"
	if err := installStep("create-expo-app", a.AppDir, cmd); err != nil {
		return nil, err
	}
	deps := readDeps(filepath.Join(n.Dir, "package.json"), "dependencies")
	for _, f := range templateFilesKeptElsewhere {
		_ = os.RemoveAll(filepath.Join(n.Dir, f))
	}
	return deps, nil
}

// AddMobile ports composite/add_mobile: an Expo app at apps/<app>_<name>, its component, CORS and docker.
// Installs run online through the pinned toolchain; the caller owns progress.StartWeb/Complete.
func AddMobile(a appdata.AppData, raw string) error {
	n := Names(a, raw)
	logx.Log(1, "BLUE", "\nAdding mobile app "+n.App+" (Expo)...")
	deps, err := scaffoldAssetsAndVersions(a, n)
	if err != nil {
		return err
	}
	if err := timed("mobile files", func() error {
		if _, err := GenMobileApp(a, n); err != nil {
			return err
		}
		if _, err := GenStore(a, n.Name); err != nil {
			return err
		}
		_, err := GenMobileKeys(a, n)
		return err
	}); err != nil {
		return err
	}
	install := func(label string) error {
		if _, err := InjectMobilePackages(a, n, deps); err != nil {
			return err
		}
		return installStep(label, a.AppDir, pnpmInstallOnline())
	}
	// The second pass pins react-native-web to the SDK's bundledNativeModules.json, read once expo is installed
	if err := install("Install packages"); err != nil {
		return err
	}
	if err := install("Install packages (pinned)"); err != nil {
		return err
	}
	if _, err := release.InjectComponentToConfig(a, n.Name, n.App, "{:"+n.App+", mobile: [:android, :ios]}"); err != nil {
		return err
	}
	if _, err := InjectMobileCors(a); err != nil {
		return err
	}
	if _, err := release.GenDockerSharedMobile(a); err != nil {
		return err
	}
	if _, err := InjectMobileDockerignore(a); err != nil {
		return err
	}
	return initdocker.SyncDocker(a)
}
