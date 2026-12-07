// Package mobile ports utils/mobile_names.ts, generators/add_mobile, injectors/add_mobile,
// injectors/add_auth/add_auth_mobile_wiring.ts and composite/add_mobile.
package mobile

import (
	"embed"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

//go:embed templates/*.tmpl
var templates embed.FS

func render(name string, vars tmpl.Vars) string {
	raw, err := templates.ReadFile("templates/" + name + ".tmpl")
	if err != nil {
		panic(err)
	}
	return tmpl.Must(string(raw), vars)
}

// MobileNames mirrors the TS MobileNames.
type MobileNames struct {
	Name  string // the component: mobile, driver_mobile
	App   string // its folder in apps/: my_app_mobile
	Dir   string // apps/my_app_mobile
	AppID string // com.my_app.driver_mobile
}

// MobileName: every mobile app's name ends in mobile.
func MobileName(raw string) string {
	if raw == "" {
		raw = "mobile"
	}
	clean := names.ToCleanSnake(raw)
	if clean == "" {
		clean = "mobile"
	}
	if clean == "mobile" || strings.HasSuffix(clean, "_mobile") {
		return clean
	}
	return clean + "_mobile"
}

// Names ports mobileNames.
func Names(a appdata.AppData, raw string) MobileNames {
	name := MobileName(raw)
	app := a.AppNameSnake + "_" + name
	return MobileNames{Name: name, App: app, Dir: filepath.Join(a.AppDir, app), AppID: "com." + a.AppNameSnake + "." + name}
}
