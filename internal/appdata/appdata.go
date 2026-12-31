// Package appdata ports readers/get_app_data.ts and readers/get_database.ts.
package appdata

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/names"
)

type AppData struct {
	AppNameCamel  string
	AppNameSnake  string
	AppNameCaps   string
	AppDir        string
	LibDir        string
	TypescriptDir string
	UiDirs        []string
	MobileDirs    []string
	WebApiDirs    []string
	WebDir        string
	UmbrellaDir   string
	DockerDir     string
	SharedDir     string
	ComponentsDir string
	BuildDir      string
	// The auth API app (<app>_auth, AuthWeb): its folder, lib, test and migration dirs, the shared
	// account UI dir, its OTP app atom and its repo (<App>.AuthRepo)
	AuthApp     string
	AuthAppAtom string
	AuthRepo    string
	AuthAppDir  string
	AuthLibDir  string
	AuthTestDir string
	// The shared account UI components: <LibDir>/lib/typescript/components/auth/account
	AuthAccountUiDir string
	// The auth repo's migrations: <app>_auth_db/priv/auth_repo/migrations
	AuthMigrationsDir string
	Database          string // "postgres" | "sqlite"
}

var umbrellaRe = regexp.MustCompile(`defmodule\s+(\w+)\.Umbrella\.MixProject`)

// Read loads AppData from mix.exs in dir (the umbrella root).
func Read(dir string) (AppData, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, "mix.exs"))
	if err != nil {
		return AppData{}, false
	}
	m := umbrellaRe.FindStringSubmatch(string(raw))
	if m == nil {
		return AppData{}, false
	}
	return FromCamel(m[1], dir, ""), true
}

// FromSnake mirrors appDataFromAppnNameSnake with home=false: the umbrella is parent/<snake>_umbrella.
func FromSnake(snake, parent, database string) AppData {
	camel := names.ToUpperCamel(snake)
	return FromCamel(camel, filepath.Join(parent, names.CamelToSnake(camel)+"_umbrella"), database)
}

func FromCamel(camel, umbrella, database string) AppData {
	snake := names.CamelToSnake(camel)
	appDir := filepath.Join(umbrella, "apps")
	lib := filepath.Join(appDir, snake)
	if database == "" {
		database = Database(lib)
	}
	docker := filepath.Join(umbrella, "docker")
	auth := snake + "_auth"
	authDir := filepath.Join(appDir, auth)
	return AppData{
		TypescriptDir:     filepath.Join(lib, "lib", "typescript"),
		MobileDirs:        scan(appDir, isMobile),
		DockerDir:         docker,
		SharedDir:         filepath.Join(docker, "shared"),
		ComponentsDir:     filepath.Join(docker, "components"),
		BuildDir:          filepath.Join(docker, "build"),
		AuthApp:           auth,
		AuthAppAtom:       ":" + auth,
		AuthRepo:          camel + ".AuthRepo",
		AuthAppDir:        authDir,
		AuthLibDir:        filepath.Join(authDir, "lib", auth),
		AuthTestDir:       filepath.Join(authDir, "test", auth),
		AuthAccountUiDir:  filepath.Join(lib, "lib/typescript/components/auth/account"),
		AuthMigrationsDir: filepath.Join(appDir, snake+"_auth_db", "priv/auth_repo/migrations"),
		AppNameCamel:      camel,
		AppNameSnake:      snake,
		AppNameCaps:       strings.ToUpper(snake),
		AppDir:            appDir,
		LibDir:            lib,
		UiDirs:            scan(appDir, isVite),
		WebApiDirs:        scan(appDir, isWebApi),
		WebDir:            filepath.Join(appDir, snake+"_web"),
		UmbrellaDir:       umbrella,
		Database:          database,
	}
}

// HasAssetStream ports readers/has_asset_stream.ts: init gave the project <App>.AssetStream.
// Projects made before it have none.
func HasAssetStream(a AppData) bool {
	_, err := os.Stat(filepath.Join(a.LibDir, "lib", a.AppNameSnake, "asset_stream.ex"))
	return err == nil
}

func hasSqlite(file string) bool {
	raw, _ := os.ReadFile(file)
	return strings.Contains(string(raw), ":ecto_sqlite3")
}

// Database: projects initialized with -sqlite carry ecto_sqlite3: in the core app deps, or, once
// imm_dep_manager holds the packages, in config/config.exs.
func Database(libDir string) string {
	if hasSqlite(filepath.Join(libDir, "mix.exs")) || hasSqlite(filepath.Join(libDir, "..", "..", "config", "config.exs")) {
		return "sqlite"
	}
	return "postgres"
}

// AppFolder: a UI's or a mobile app's folder in apps/ (my_app_ui, my_app_driver_mobile).
func (a AppData) AppFolder(name string) (app, dir string) {
	app = a.AppNameSnake + "_" + name
	return app, filepath.Join(a.AppDir, app)
}

// IsViteProject: a UI is a Vite project.
func IsViteProject(dir string) bool { return isVite(dir) }

// A mobile (Expo) app: a folder whose app.json holds an expo config.
func isMobile(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "app.json"))
	return err == nil && strings.Contains(string(raw), `"expo"`)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func isVite(dir string) bool { return exists(filepath.Join(dir, "vite.config.ts")) }

func isWebApi(dir string) bool {
	if !exists(filepath.Join(dir, "mix.exs")) {
		return false
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "lib"))
	for _, e := range entries {
		if e.IsDir() && exists(filepath.Join(dir, "lib", e.Name(), "router.ex")) {
			return true
		}
	}
	return false
}

type dated struct {
	path string
	t    int64
}

// scan returns matching app dirs, oldest first like sortByBirthtime.
func scan(appDir string, match func(string) bool) []string {
	entries, _ := os.ReadDir(appDir)
	found := []dated{}
	for _, e := range entries {
		p := filepath.Join(appDir, e.Name())
		if !e.IsDir() || !match(p) {
			continue
		}
		info, _ := e.Info()
		found = append(found, dated{p, birth(info)})
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].t < found[j].t })
	out := make([]string, len(found))
	for i, f := range found {
		out[i] = f.path
	}
	return out
}
