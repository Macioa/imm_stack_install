// Package react ports generators/gen_react and injectors/gen_react.
package react

import (
	"embed"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/mark"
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

func nameVars(g genfile.Generator) tmpl.Vars {
	return tmpl.Merge(tmpl.FromNames(g.Name), tmpl.Vars{"appstate": g.Generate.AppState, "AppNameCamel": g.App.AppNameCamel})
}

type headed struct{ header, definition string }

var payloadArgRe = regexp.MustCompile(`,\s*(\w+)\s*:`)

func customReducer(header string) string {
	extra := ""
	if m := payloadArgRe.FindStringSubmatch(header); m != nil {
		extra = "\n      void " + m[1] + ";"
	}
	return header + " {\n      // TODO: implement custom reducer " + extra + "\n      return state;\n    }"
}

func pick(list []string, generated []headed, custom func(string) string) []string {
	out := []string{}
	for _, item := range list {
		def := ""
		for _, g := range generated {
			if g.header == item {
				def = g.definition
				break
			}
		}
		if def == "" {
			def = custom(item)
		}
		out = append(out, def)
	}
	return out
}

// liveReducers ports LIVE_REDUCERS: mount, insert and remove for the live stream.
func liveReducers(v tmpl.Vars) []headed {
	return []headed{
		{render("red_mount_h", v), render("red_mount", v)},
		{render("red_insert_h", v), render("red_insert", v)},
		{render("red_remove_h", v), render("red_remove", v)},
	}
}

// pageReducers ports PAGE_REDUCERS: the reducer that keeps the list's page details.
func pageReducers(v tmpl.Vars) []headed {
	return []headed{{render("red_page_h", v), render("red_page", v)}}
}

// pageSelectors ports PAGE_SELECTORS.
func pageSelectors(v tmpl.Vars) []headed {
	return []headed{{render("sel_page_h", v), render("sel_page", v)}}
}

// samplePage ports SAMPLE_PAGE (state/unlisted.ts): the page details the state tests use.
const samplePage = "{ page_number: 2, page_size: 100, total_entries: 250, total_pages: 3 }"

// pages ports pages (state/unlisted.ts): an entity with requests keeps its list's page details.
func pages(g genfile.Generator) bool { return g.Generate.Requests != nil }

// withUnlisted ports with_unlisted (state/unlisted.ts): the listed headers, then the needed
// generated headers the genfile did not list.
func withUnlisted(listed []string, needed []headed) []string {
	out := append([]string{}, listed...)
	for _, n := range needed {
		if !slices.Contains(listed, n.header) {
			out = append(out, n.header)
		}
	}
	return out
}

// withUnlistedReducers ports with_unlisted_reducers: the live reducers liveRequests needs and the
// page reducer requests need.
func withUnlistedReducers(g genfile.Generator) []string {
	v := nameVars(g)
	listed, needed := []string{}, []headed{}
	if g.Generate.StateSlice != nil {
		listed = g.Generate.StateSlice.Reducers
	}
	if g.Generate.LiveRequests != nil {
		needed = append(needed, liveReducers(v)...)
	}
	if pages(g) {
		needed = append(needed, pageReducers(v)...)
	}
	return withUnlisted(listed, needed)
}

// withUnlistedSelectors ports with_unlisted_selectors.
func withUnlistedSelectors(g genfile.Generator) []string {
	listed, needed := []string{}, []headed{}
	if g.Generate.StateSlice != nil {
		listed = g.Generate.StateSlice.Selectors
	}
	if pages(g) {
		needed = pageSelectors(nameVars(g))
	}
	return withUnlisted(listed, needed)
}

func reducers(g genfile.Generator) []string {
	v := nameVars(g)
	return pick(withUnlistedReducers(g), append(append([]headed{
		{render("red_0", v), render("red_1", v)},
		{render("red_2", v), render("red_3", v)},
	}, liveReducers(v)...), pageReducers(v)...), customReducer)
}

// reducerTests ports get_reducer_tests: each generated test is keyed by its reducer's header.
func reducerTests(g genfile.Generator) []string {
	v := nameVars(g)
	one, many := render("red_0", v), render("red_2", v)
	live := liveReducers(v)
	return pick(withUnlistedReducers(g), []headed{
		{one, render("red_6", tmpl.Merge(v, tmpl.Vars{"header": one}))},
		{many, render("red_8", tmpl.Merge(v, tmpl.Vars{"header": many}))},
		{live[0].header, render("red_mount_test", v)},
		{live[1].header, render("red_insert_test", v)},
		{live[2].header, render("red_remove_test", v)},
		{pageReducers(v)[0].header, render("red_page_test", tmpl.Merge(v, tmpl.Vars{"SAMPLE_PAGE": samplePage}))},
	}, func(h string) string { return render("red_9", tmpl.Vars{"header": h}) })
}

func selectors(g genfile.Generator) []string {
	v := nameVars(g)
	n := g.Name
	one := "const select" + n.SingleUpperCamel + " = (state: GenericAppState) => state." + n.SingleUpperCamel + "Store." + n.SingleLowerCamel + ";"
	return pick(withUnlistedSelectors(g), append([]headed{
		{render("sel_0", v), one},
		{render("sel_2", v), render("sel_3", v)},
	}, pageSelectors(v)...), func(h string) string { return render("sel_4", tmpl.Vars{"header": h}) })
}

func selectorTests(g genfile.Generator) []string {
	v := nameVars(g)
	one, many := render("sel_5", v), render("sel_7", v)
	return pick(withUnlistedSelectors(g), []headed{
		{one, render("sel_6", tmpl.Merge(v, tmpl.Vars{"header": one}))},
		{many, render("sel_8", tmpl.Merge(v, tmpl.Vars{"header": many}))},
		{render("sel_page_h", v), render("sel_page_test", tmpl.Merge(v, tmpl.Vars{"SAMPLE_PAGE": samplePage}))},
	}, func(h string) string { return render("sel_9", tmpl.Vars{"header": h}) })
}

var leadingWord = regexp.MustCompile(`^\w+`)

// reducerExports: r.match(/^\w+/)?.[0], which is undefined (printed "") on a miss.
func reducerExports(rs []string) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, leadingWord.FindString(r))
	}
	return out
}

var constName = fsgen.MustRe(`(?<=\bconst\s)\w+`, "")

func selectorExports(ss []string) []string {
	out := []string{}
	for _, s := range ss {
		m, _ := constName.FindStringMatch(s)
		if m != nil {
			out = append(out, m.String())
		} else {
			out = append(out, "")
		}
	}
	return out
}

var loremDict = map[string]string{
	"number":  "Math.floor(Math.random() * 100)",
	"string":  "Lorem.generateWords(3)",
	"boolean": "Math.random() > 0.5",
	"object":  "({ lorem: Lorem.generateWords(1), ipsum: Lorem.generateWords(2) })",
	"array":   `Lorem.generateWords(3).split(" ")`,
	"any":     "Lorem.generateSentences(1)",
}

// lorem ports loremFunctions: a list type (number[]) gets a list of its inner sample; an unknown
// type gets a sentence.
func lorem(t string) string {
	if strings.HasSuffix(t, "[]") {
		return "[" + lorem(strings.TrimSuffix(t, "[]")) + "]"
	}
	if v, ok := loremDict[t]; ok {
		return v
	}
	return loremDict["any"]
}

func typeEX(types genfile.Types, keys ...string) []genfile.Field {
	for _, k := range keys {
		if t := types[k]; t != nil {
			return t.EX
		}
	}
	return nil
}

func typeTS(types genfile.Types, keys ...string) []genfile.Field {
	for _, k := range keys {
		if t := types[k]; t != nil {
			return t.TS
		}
	}
	return nil
}

func fieldList(fs []genfile.Field, value func(string) string) []string {
	parts := []string{}
	for _, f := range fs {
		parts = append(parts, f.Key+": "+value(f.Value))
	}
	return parts
}

func joinFields(fs []genfile.Field, sep string, value func(string) string) string {
	return strings.Join(fieldList(fs, value), sep)
}

func same(s string) string { return s }

// GenEntityStore ports state/index.ts (and its test file).
func GenEntityStore(g genfile.Generator, types genfile.Types) error {
	n, gen := g.Name, g.Generate
	sc := n.SingleUpperCamel
	slice := ""
	if gen.StateSlice != nil {
		slice = gen.StateSlice.Name
	}
	typeSrc := typeTS(types, "TsType", "ImmutableGlobal")
	stateSrc := typeTS(types, "AppState", "ImmutableGlobal")
	initialSrc := typeTS(types, "InitialAppState")
	rs := reducers(g)
	ss := selectors(g)
	rx, sx := reducerExports(rs), selectorExports(ss)

	// An entity with requests also keeps its list's page details
	pageState, pageInitial, pageImport := []string{}, []string{}, ""
	if pages(g) {
		pageState = []string{n.PluralLowerCamel + "Page: PageMeta | null"}
		pageInitial = []string{n.PluralLowerCamel + "Page: null"}
		pageImport = `import type { PageMeta } from "../requests";`
	}
	typeDef := mark.Mark("type "+gen.TsType+" = {id: number;\n"+joinFields(typeSrc, ";\n", same)+"}", sc, "TYPEDEF", "TS")
	state := mark.Mark("interface "+gen.AppState+" {"+strings.Join(append(fieldList(stateSrc, same), pageState...), ";\n")+"}", sc, "APPSTATE", "TS")
	v := tmpl.Merge(nameVars(g), tmpl.Vars{
		"tstype":           gen.TsType,
		"factoryFunKeys":   joinFields(typeSrc, ",\n", lorem),
		"initialStateKeys": strings.Join(append(fieldList(initialSrc, same), pageInitial...), ",\n"),
	})
	factoryFun := mark.Mark(render("factory", v), sc, "FACTORY", "TS")
	initialState := mark.Mark(render("initial_state", v), sc, "INITIAL_APPSTATE", "TS")

	markedReducers, markedSelectors := []string{}, []string{}
	for _, r := range rs {
		markedReducers = append(markedReducers, mark.Mark(r, sc, "REDUCER", "TS"))
	}
	for _, s := range ss {
		markedSelectors = append(markedSelectors, mark.Mark(s, sc, "SELECTOR", "TS"))
	}
	sliceCode := "\nconst " + slice + " = createSlice({\n      name: \"" + sc + "\",\n      initialState: initial" + gen.AppState +
		"State,\n      reducers: {\n        " + strings.Join(markedReducers, ",\n") + "\n      },\n    });\nconst " + sc +
		"Reducer = " + slice + ".reducer;\n\n" + strings.Join(markedSelectors, "\n") + "\n"

	exportVars := compact([]string{
		when(gen.AppState != "", "initial"+gen.AppState+"State"),
		when(gen.Factory, gen.TsType+"Factory"),
		when(slice != "", sc+"Reducer"),
	}, sx...)
	exports := compact([]string{
		when(slice != "", "const { "+strings.Join(rx, ", ")+" } = "+slice+".actions\nexport { "+strings.Join(rx, ", ")+" }"),
		when(gen.TsType != "" || gen.AppState != "", "export type { "+gen.TsType+", "+gen.AppState+", GenericAppState }"),
		"export { " + strings.Join(exportVars, ", ") + " }",
		when(slice != "", "export default "+slice),
	})
	generic := mark.Mark(render("generic_app_state", v), sc, "GENERIC_APPSTATE", "TS")

	content := render("store_doc", v) + "import { createSlice } from \"@reduxjs/toolkit\";\nimport type { PayloadAction } from \"@reduxjs/toolkit\";\n" +
		pageImport + "\n" +
		when(gen.Factory, `import Lorem from "../utils/lorem";`) + "\n" +
		when(gen.LiveRequests != nil, `import { reconcile, upsertAllAt, withoutIds } from "../utils/list";`) + "\n" +
		when(gen.TsType != "", `import type { EntityReadProps, EntityWriteProps } from "../utils/props";`) + "\n\n" +
		when(gen.TsType != "", "\n"+typeDef+"\n") + "\n" +
		when(gen.AppState != "", "\n"+state+"\n") + "\n" +
		when(gen.AppState != "", "\n"+initialState+"\n") + "\n" +
		when(gen.Factory, "\n"+factoryFun+"\n") + "\n" +
		when(slice != "", "\n"+sliceCode+"\n") + "\n\n" +
		generic + "\n\n" +
		when(gen.TsType != "", "export type "+sc+"ReadProps = EntityReadProps<"+gen.TsType+", \""+n.SingleLowerCamel+"\", \""+n.PluralLowerCamel+"\">;\nexport type "+sc+"WriteProps = EntityWriteProps<"+gen.TsType+">;") +
		"\n\n" + strings.Join(exports, "\n") + "\n"

	dir := filepath.Join(g.App.LibDir, "lib/typescript/state/")
	if _, err := fsgen.Generate(dir, sc+".tsx", content, "gen_entity_store"); err != nil {
		return err
	}
	if !gen.Test {
		return nil
	}
	return genStateTests(g, rx, sx, slice)
}

func genStateTests(g genfile.Generator, rx, sx []string, slice string) error {
	sc := g.Name.SingleUpperCamel
	head := "\n    import " + slice + ", {\n  " + strings.Join(rx, ", ") + ",\n  " + strings.Join(sx, ", ") + ",\n  " +
		when(g.Generate.Factory, sc+"Factory") + ",\n  initial" + sc + "StoreStateState,\n} from \"./" + sc + "\";\n    "
	rt, st := []string{}, []string{}
	for _, t := range reducerTests(g) {
		rt = append(rt, mark.Mark(t, sc, "REDUCER TEST", "TS"))
	}
	for _, t := range selectorTests(g) {
		st = append(st, mark.Mark(t, sc, "SELECTOR TEST", "TS"))
	}
	content := head + "\n\n" + strings.Join(rt, "\n") + "\n\n" + strings.Join(st, "\n")
	_, err := fsgen.Generate(filepath.Join(g.App.LibDir, "lib/typescript/state/"), sc+".test.tsx", content, "")
	return err
}

func when(ok bool, s string) string {
	if ok {
		return s
	}
	return ""
}

// compact drops empty entries, like [...].filter((v) => !!v).
func compact(list []string, more ...string) []string {
	out := []string{}
	for _, s := range append(list, more...) {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// apiRequestBase ports api_request_base.ts: request imports and base URL for the genfile's API.
// The main web app ("web") is the default API_URL. An add_api app runs on its own port: the
// server writes VITE_UI_<API>_URL to the UI .env at boot, and the emitted requests read it. The
// account travels in the access token, so a tenant entity needs nothing extra.
func apiRequestBase(api, indexPath string, names []string) (imports, constants, base string) {
	if api == "" {
		api = "web"
	}
	importLine := func(more ...string) string {
		all := append(append([]string{"Request"}, names...), more...)
		return "import { " + strings.Join(all, ", ") + " } from \"" + indexPath + "\";"
	}
	if api == "web" {
		return importLine(), "", ""
	}
	envKey := "VITE_UI_" + strings.ToUpper(api) + "_URL"
	return importLine("withSlash"),
		"\nconst apiUrl = (import.meta as any).env[\"" + envKey + "\"];\nconst baseUrl = apiUrl ? `${withSlash(apiUrl)}api/` : undefined;\n",
		"baseUrl, "
}

// GenEntityRequests ports gen_entitiy_requests.ts.
func GenEntityRequests(g genfile.Generator) (string, error) {
	if g.Generate.Requests == nil {
		return "", nil
	}
	imports, constants, base := apiRequestBase(g.Target.Api, "./index", []string{"dispatchSingle", "pageOf"})
	v := tmpl.Merge(nameVars(g), tmpl.Vars{"requestImports": imports, "constants": constants, "base": base})
	sc := g.Name.SingleUpperCamel
	apis := []string{}
	for _, t := range []string{"req_3", "req_4", "req_5", "req_6", "req_7"} {
		apis = append(apis, mark.Mark(render(t, v), sc, "REQUEST_API", "TS"))
	}
	content := strings.Join([]string{render("req_0", v), strings.Join(apis, "\n"), render("req_1", v)}, "\n")
	return fsgen.Generate(filepath.Join(g.App.LibDir, "lib/typescript/requests/"), sc+".tsx", content, "gen_entity_requests")
}

// GenEntityApiResponse ports gen_entity_api_response.ts.
func GenEntityApiResponse(g genfile.Generator) (string, error) {
	sc := g.Name.SingleUpperCamel
	v := nameVars(g)
	content := render("api_response_doc", v) + mark.Mark(render("api_response", v), sc, "API_RESPONSE", "TS")
	return fsgen.Generate(filepath.Join(g.App.LibDir, "lib/typescript/requests"), sc+"Response.tsx", content, "gen_entity_api_response")
}

// AddReducerToGlobal ports add_reducer_to_global.ts: the genfile's ui (default: every UI and
// mobile app) gets the reducer wired into its store once; apps without a store are skipped.
func AddReducerToGlobal(g genfile.Generator) (string, error) {
	out := []string{}
	for _, dir := range g.Target.StoreDirs {
		file, err := addReducerToStore(g, dir)
		if err != nil {
			return strings.Join(out, "\n"), err
		}
		if file != "" {
			out = append(out, file)
		}
	}
	return strings.Join(out, "\n"), nil
}

func addReducerToStore(g genfile.Generator, uiDir string) (string, error) {
	file := filepath.Join(uiDir, "src/store/index.tsx")
	if _, err := os.Stat(file); err != nil {
		return "", nil
	}
	sc, appstate := g.Name.SingleUpperCamel, g.Generate.AppState
	additions := []struct{ pattern, add string }{
		{`import\s.*`, "\nimport type { " + appstate + " } from '@state/" + sc + "';\nimport { " + sc + "Reducer } from '@state/" + sc + "';"},
		{`reducer\:\scombineReducers\(\{`, "\n" + sc + "Store: " + sc + "Reducer,"},
		{`type\s+[A-Za-z0-9_]+State\s+\=\s+\{`, "\n  " + sc + "Store: " + appstate + ";"},
	}
	wired := regexp.MustCompile(`\b` + regexp.QuoteMeta(sc) + `Store:`)
	return fsgen.Inject(file, []fsgen.Injection{{Kind: fsgen.Replace, Fn: func(content string) string {
		if wired.MatchString(content) {
			return content
		}
		for _, a := range additions {
			re := fsgen.MustRe(a.pattern, "")
			content, _ = re.Replace(content, "$0"+strings.ReplaceAll(a.add, "$", "$$"), -1, 1)
		}
		return content
	}}}, fsgen.InjectOpts{Caller: "addReducerToGlobal"})
}

// GenEntityLiveRequests ports gen_entity_live_requests.ts: requests/<Entity>Live.tsx.
func GenEntityLiveRequests(g genfile.Generator) (string, error) {
	if g.Generate.LiveRequests == nil {
		return "", nil
	}
	v := tmpl.Merge(nameVars(g), tmpl.Vars{"hook": g.Generate.LiveRequests.Name})
	sc := g.Name.SingleUpperCamel
	return fsgen.Generate(filepath.Join(g.App.LibDir, "lib/typescript/requests/"), sc+"Live.tsx", render("live_requests", v), "gen_entity_live_requests")
}
