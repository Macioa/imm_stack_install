package genfile

// Ports readers/genfile/gen_target.ts: where a genfile's code goes. The web API (api, default
// "web"), the database (db, default the main one) and the UIs whose stores get the reducer (ui,
// default every UI and mobile app).

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/db"
	"github.com/Macioa/imm_stack_install/internal/names"
)

// SchemaOptions is the web app's `generators:` config, the options phx.gen.schema reads.
type SchemaOptions struct {
	BinaryId      bool
	TimestampType string
}

type Target struct {
	Api       string // web, or an add_api name
	WebDir    string // apps/my_app_web or apps/my_app_billing
	WebLib    string // my_app_web or my_app_billing: the folder under lib/
	WebModule string // MyAppWeb or BillingWeb
	// the web app's `generators:` config, the options phx.gen.schema reads
	SchemaOptions SchemaOptions
	Db            db.Names
	MigrationDir  string // the db's migrations folder: apps/<db>/priv/<repo>/migrations
	StoreDirs     []string
}

func missing(kind, name, dir string) error {
	return fmt.Errorf("genfile %s: \"%s\" not found (%s). Add it first or fix the name", kind, name, dir)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

var (
	timestampTypeRe = regexp.MustCompile(`timestamp_type:\s*:(\w+)`)
	binaryIdRe      = regexp.MustCompile(`binary_id:\s*true`)
)

// schemaOptions ports schemaOptions: the web app's `config :<web>, generators: [...]`, binary ids
// and the timestamp type.
func schemaOptions(umbrellaDir, webLib string) SchemaOptions {
	raw, _ := os.ReadFile(filepath.Join(umbrellaDir, "config/config.exs"))
	gens := ""
	re := regexp.MustCompile(`config :` + regexp.QuoteMeta(webLib) + `,\s*generators: \[([^\]]*)\]`)
	if m := re.FindStringSubmatch(string(raw)); m != nil {
		gens = m[1]
	}
	o := SchemaOptions{BinaryId: binaryIdRe.MatchString(gens), TimestampType: "naive_datetime"}
	if m := timestampTypeRe.FindStringSubmatch(gens); m != nil {
		o.TimestampType = m[1]
	}
	return o
}

// ApiTarget ports apiTarget: "web" is the main web app (MyAppWeb); any other name is an add_api
// app (<Name>Web). Only the API fields of the Target are set.
func ApiTarget(a appdata.AppData, api string) (Target, error) {
	t := Target{Api: api, WebLib: a.AppNameSnake + "_" + api}
	t.WebDir = filepath.Join(a.AppDir, t.WebLib)
	if !exists(t.WebDir) {
		return t, missing("api", api, t.WebDir)
	}
	t.WebModule = names.Camelize(api) + "Web"
	if api == "web" {
		t.WebModule = a.AppNameCamel + "Web"
	}
	t.SchemaOptions = schemaOptions(a.UmbrellaDir, t.WebLib)
	return t, nil
}

// GenTarget ports genTarget.
func GenTarget(a appdata.AppData, api, dbName string, ui []string, uiPath string) (Target, error) {
	if api == "" {
		api = "web"
	}
	if dbName == "" {
		dbName = a.AppNameSnake
	}
	t, err := ApiTarget(a, api)
	if err != nil {
		return t, err
	}
	t.Db = db.DbNames(a, dbName, nil)
	if !t.Db.Main && !exists(t.Db.DbDir) {
		return t, missing("db", dbName, t.Db.DbDir)
	}
	t.MigrationDir = db.MainMigrationDir(a)
	if !t.Db.Main {
		t.MigrationDir = filepath.Join(t.Db.DbDir, t.Db.PrivDir, "migrations")
	}
	dirs, err := storeTargets(a, ui, uiPath)
	t.StoreDirs = dirs
	return t, err
}

func storeTargets(a appdata.AppData, ui []string, uiPath string) ([]string, error) {
	all := append(append([]string{}, a.UiDirs...), a.MobileDirs...)
	want := append([]string{}, ui...)
	if uiPath != "" {
		want = append(want, uiPath)
	}
	if len(want) == 0 {
		return all, nil
	}
	out := []string{}
	for _, name := range want {
		dir, err := uiDir(a, all, name)
		if err != nil {
			return nil, err
		}
		out = append(out, dir)
	}
	return out, nil
}

// uiDir: a UI by its add_ui / add_mobile name (admin), its folder name or a legacy ui_path.
func uiDir(a appdata.AppData, all []string, name string) (string, error) {
	s := a.AppNameSnake
	candidates := map[string]bool{name: true, s + "_" + name: true, s + "_" + name + "_ui": true, s + "_" + name + "_mobile": true}
	abs, _ := filepath.Abs(name)
	bases := []string{}
	for _, dir := range all {
		da, _ := filepath.Abs(dir)
		if candidates[filepath.Base(dir)] || da == abs {
			return dir, nil
		}
		bases = append(bases, filepath.Base(dir))
	}
	return "", missing("ui", name, strings.Join(bases, ", "))
}
