package db

// Ports utils/db_names.ts.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

// Aspects add_db accepts.
var Aspects = []string{"time_series", "vector"}

type Names struct {
	Name        string // auth, or the app name for the main database
	Main        bool
	OtpApp      string // my_app_auth_db
	OtpAppCamel string // MyAppAuthDb
	Component   string // auth_db
	Repo        string // MyApp.AuthRepo; MyApp.Repo for the main database
	RepoFile    string // auth_repo.ex
	EnvPrefix   string // AUTH; MY_APP for the main database
	UrlEnv      string // AUTH_DATABASE_URL
	DbDir       string // <umbrella>/apps/my_app_auth_db
	PrivDir     string // priv/auth_repo
	Aspects     []string
}

type AppData struct {
	appdata.AppData
	Names
}

var camelRe = regexp.MustCompile(`(^|_)([a-z0-9])`)

func camel(snake string) string {
	return camelRe.ReplaceAllStringFunc(snake, func(m string) string { return strings.ToUpper(strings.TrimPrefix(m, "_")) })
}

// DbNames: add_db auth -> my_app_auth_db holding MyApp.AuthRepo; add_db my_app (or main) -> my_app_db holding MyApp.Repo.
func DbNames(a appdata.AppData, name string, aspects []string) Names {
	n := strings.TrimSuffix(name, "_db")
	main := n == a.AppNameSnake || n == "main"
	otp, prefix, base, comp, repoMid := a.AppNameSnake+"_"+n+"_db", n+"_", n, n+"_db", camel(n)
	if main {
		otp, prefix, base, comp, repoMid = a.AppNameSnake+"_db", "", a.AppNameSnake, "db", ""
	}
	if aspects == nil {
		aspects = []string{}
	}
	return Names{
		Name: base, Main: main, OtpApp: otp, OtpAppCamel: camel(otp), Component: comp,
		Repo: a.AppNameCamel + "." + repoMid + "Repo", RepoFile: prefix + "repo.ex",
		EnvPrefix: strings.ToUpper(base), UrlEnv: strings.ToUpper(base) + "_DATABASE_URL",
		DbDir: filepath.Join(a.AppDir, otp), PrivDir: "priv/" + prefix + "repo", Aspects: aspects,
	}
}

func DbAppData(a appdata.AppData, name string, aspects []string) AppData {
	return AppData{a, DbNames(a, name, aspects)}
}

// MainMigrationDirFlag: entities go to the main database's migrations once it is its own app (add_db).
func MainMigrationDirFlag(a appdata.AppData) string {
	if _, err := os.Stat(DbNames(a, a.AppNameSnake, nil).DbDir); err != nil {
		return ""
	}
	return " --migration-dir ../" + a.AppNameSnake + "_db/priv/repo/migrations"
}

// MainMigrationDir: the same folder as a path from the umbrella, for files written without phx generators.
func MainMigrationDir(a appdata.AppData) string {
	dir := DbNames(a, a.AppNameSnake, nil).DbDir
	if _, err := os.Stat(dir); err == nil {
		return filepath.Join(dir, "priv/repo/migrations")
	}
	return filepath.Join(a.LibDir, "priv/repo/migrations")
}

// MainRepoFile: the main repo, in the main database's app, or the core app's in older projects.
func MainRepoFile(a appdata.AppData) string {
	base := a.LibDir
	if dir := DbNames(a, a.AppNameSnake, nil).DbDir; exists(dir) {
		base = dir
	}
	return filepath.Join(base, "lib", a.AppNameSnake, "repo.ex")
}

// HasTenantRepo: true once the first tenant entity has limited the main repo's queries to an account.
func HasTenantRepo(a appdata.AppData) bool {
	raw, err := os.ReadFile(MainRepoFile(a))
	return err == nil && strings.Contains(string(raw), "def put_account_id")
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
