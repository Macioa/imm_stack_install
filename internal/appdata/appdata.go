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
	AppNameCamel string
	AppNameSnake string
	AppNameCaps  string
	AppDir       string
	LibDir       string
	UiDirs       []string
	WebApiDirs   []string
	WebDir       string
	UmbrellaDir  string
	Database     string // "postgres" | "sqlite"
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
	return AppData{
		AppNameCamel: camel,
		AppNameSnake: snake,
		AppNameCaps:  strings.ToUpper(snake),
		AppDir:       appDir,
		LibDir:       lib,
		UiDirs:       scan(appDir, isVite),
		WebApiDirs:   scan(appDir, isWebApi),
		WebDir:       filepath.Join(appDir, snake+"_web"),
		UmbrellaDir:  umbrella,
		Database:     database,
	}
}

// Database: projects initialized with -sqlite carry ecto_sqlite3 in the core app deps.
func Database(libDir string) string {
	raw, _ := os.ReadFile(filepath.Join(libDir, "mix.exs"))
	if strings.Contains(string(raw), ":ecto_sqlite3") {
		return "sqlite"
	}
	return "postgres"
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
