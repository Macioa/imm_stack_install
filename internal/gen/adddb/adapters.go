package adddb

import (
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/add_db/adapters.ts: the time-series and vector facades, in the core app once
// per project.

func facade(app, camelName, module, doc, examples, callbacks, calls string) string {
	return render("facade", tmpl.Vars{"app": app, "camel": camelName, "module": module, "doc": doc, "examples": examples, "callbacks": callbacks, "calls": calls})
}

func adapter(d DbAppData, module, file, kind string) error {
	dir := filepath.Join(d.LibDir, "lib", d.AppNameSnake)
	api := facade(d.AppNameSnake, d.AppNameCamel, module, render(kind+"_doc", nil), render(kind+"_examples", tmpl.Vars{"AppNameCamel": d.AppNameCamel}), render(kind+"_callbacks", nil), render(kind+"_calls", nil))
	postgres := render(kind+"_postgres", tmpl.Vars{"AppNameCamel": d.AppNameCamel, "AppNameSnake": d.AppNameSnake, "IDENT": render("ident", nil)})
	caller := "add_db_" + kind + "_adapter"
	return cmdutil.Parallel(
		func() (string, error) { return generateOnce(dir, file+".ex", api, caller) },
		func() (string, error) { return generateOnce(filepath.Join(dir, file), "postgres.ex", postgres, caller) },
	)
}

func AddDbTimeSeriesAdapter(d DbAppData) error {
	return adapter(d, "TimeSeries", "time_series", "time_series")
}

func AddDbVectorAdapter(d DbAppData) error { return adapter(d, "Vector", "vector", "vector") }
