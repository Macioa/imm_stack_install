package tmpl

import (
	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/names"
)

// FromNames exposes Names fields under their TS names, both bare and as name.<field>.
func FromNames(n names.Names) Vars {
	fields := map[string]string{
		"singleSnake":      n.SingleSnake,
		"pluralSnake":      n.PluralSnake,
		"singleLowerCamel": n.SingleLowerCamel,
		"singleUpperCamel": n.SingleUpperCamel,
		"singleCAPS":       n.SingleCAPS,
		"pluralLowerCamel": n.PluralLowerCamel,
		"pluralUpperCamel": n.PluralUpperCamel,
		"singleChar":       n.SingleChar,
	}
	out := Vars{}
	for k, v := range fields {
		out[k] = v
		out["name."+k] = v
	}
	return out
}

// FromApp exposes AppData string fields under their TS names.
func FromApp(a appdata.AppData) Vars {
	return Vars{
		"AppNameCamel": a.AppNameCamel,
		"AppNameSnake": a.AppNameSnake,
		"AppNameCaps":  a.AppNameCaps,
		"AppDir":       a.AppDir,
		"LibDir":       a.LibDir,
		"WebDir":       a.WebDir,
		"UmbrellaDir":  a.UmbrellaDir,
	}
}
