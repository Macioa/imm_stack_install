package phoenix

// Ports generators/gen_phoenix/gen_phx_context/live.ts, generators/gen_phoenix/gen_phx_live and
// injectors/gen_phoenix/inject_live_router.ts.

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

func isLive(dict tmpl.Vars) bool { return dict["live"] == "true" }

// broadcast ports broadcast in gen_phx_context/live.ts.
func broadcast(dict tmpl.Vars, event string) string {
	if !isLive(dict) {
		return ""
	}
	return " |> Broadcast.records(@topic, :" + event + ")"
}

// broadcastDeleted ports broadcast_deleted.
func broadcastDeleted(dict tmpl.Vars, deleted string) string {
	if !isLive(dict) {
		return "_ = " + deleted
	}
	return "Broadcast.records(" + deleted + ", @topic, :deleted)"
}

// livePubsub ports live_pubsub.
func livePubsub(dict tmpl.Vars) string {
	if !isLive(dict) {
		return ""
	}
	return render("live_pubsub", dict)
}

// liveVars are the context templates' ${broadcast(...)} expressions, keyed by their source text.
func liveVars(dict tmpl.Vars) tmpl.Vars {
	return tmpl.Vars{
		`broadcast(dict, "created")`:         broadcast(dict, "created"),
		`broadcast(dict, "updated")`:         broadcast(dict, "updated"),
		`broadcast(dict, "deleted")`:         broadcast(dict, "deleted"),
		`broadcast_deleted(dict, "deleted")`: broadcastDeleted(dict, "deleted"),
	}
}

var liveOpts = map[string]string{"insert": "", "insert_at_start": ", at: 0", "insert_at_end": ", at: -1"}

// handledEventClauses ports handled_event_clauses.
func handledEventClauses(live genfile.Live, plural, schema string) string {
	insert := func(event, op string) string {
		if op == "" {
			return ""
		}
		return "  def handle_info({:" + event + ", [%" + schema + "{} | _] = " + plural + "}, socket),\n" +
			"    do: {:noreply, Enum.reduce(" + plural + ", socket, &stream_insert(&2, :" + plural + ", &1" + liveOpts[op] + "))}\n\n"
	}
	out := insert("created", live.Created) + insert("updated", live.Updated)
	if live.Deleted != "" {
		out += "  def handle_info({:deleted, [%" + schema + "{} | _] = " + plural + "}, socket),\n" +
			"    do: {:noreply, Enum.reduce(" + plural + ", socket, &stream_delete(&2, :" + plural + ", &1))}\n\n"
	}
	return out
}

// GenPhxLive ports gen_phx_live: <Entity>Live.Stream and <Entity>Live.SSE, with the target app's
// LiveSSE when the app has none (an add_api app starts without it).
func GenPhxLive(g genfile.Generator) (string, error) {
	n, t, live := g.Name, g.Target, *g.Generate.Live
	vars := tmpl.Vars{
		"AppNameCamel":        g.App.AppNameCamel,
		"WebModule":           t.WebModule,
		"singleUpperCamel":    n.SingleUpperCamel,
		"singleSnake":         n.SingleSnake,
		"pluralSnake":         n.PluralSnake,
		"contextName":         g.Generate.Context.Name,
		"handledEventClauses": handledEventClauses(live, n.PluralSnake, n.SingleUpperCamel),
		"authPlug":            authPlug(live.AuthTags),
	}
	dir := filepath.Join(t.WebDir, "lib/"+t.WebLib+"/live/"+n.SingleSnake+"_live")
	shared, err := GenLiveSse(t)
	if err != nil {
		return shared, err
	}
	a, err := fsgen.Generate(dir, "stream.ex", render("live_stream", vars), "gen_phx_live")
	if err != nil {
		return shared + a, err
	}
	b, err := fsgen.Generate(dir, "sse.ex", render("live_sse", vars), "gen_phx_live")
	return shared + a + b, err
}

var (
	sseScope = regexp.MustCompile(`(?m)^  scope "/sse", [\w.]+ do\n\s*pipe_through[\s(]{1,3}:sse\)?`)
	apiScope = regexp.MustCompile(`(?m)^  scope "/api", [\w.]+ do\n`)
)

// sseRouterBlock ports sse_router_block in injectors/init_phoenix/inject_live_view_to_web.ts.
func sseRouterBlock(web string, signIn bool) string {
	plug := ""
	if signIn {
		plug = "\n    plug(" + authWeb + ".Plugs.ApiAuth)"
	}
	return "pipeline :sse do" + plug + "\n  end\n\n  scope \"/sse\", " + web + " do\n    pipe_through(:sse)\n  end\n\n  "
}

// sseScopeMatch finds SSE_SCOPE, whose lookahead (?=\s*\n) Go's regexp lacks.
func sseScopeMatch(content string) []int {
	for _, m := range sseScope.FindAllStringIndex(content, -1) {
		rest := content[m[1]:]
		ws := rest[:len(rest)-len(strings.TrimLeft(rest, " \t\r\n\f\v"))]
		if strings.Contains(ws, "\n") {
			return m
		}
	}
	return nil
}

// InjectLiveRouter ports inject_live_router: GET /sse/<entity> to <Entity>Live.SSE.
func InjectLiveRouter(g genfile.Generator) (string, error) {
	n, t := g.Name, g.Target
	file := filepath.Join(t.WebDir, "lib/"+t.WebLib+"/router.ex")
	route := "\n    get(\"/" + n.SingleSnake + "\", " + n.SingleUpperCamel + "Live.SSE, [])"
	routed := regexp.MustCompile(`get[\s(]+"/` + regexp.QuoteMeta(n.SingleSnake) + `",\s*` + regexp.QuoteMeta(n.SingleUpperCamel) + `Live\.SSE\b`)
	hasAuth := appdata.HasAuthApp(g.App)
	withPipeline := func(content string) string {
		if sseScopeMatch(content) != nil {
			return content
		}
		m := apiScope.FindStringIndex(content)
		if m == nil {
			return content
		}
		block := "  " + sseRouterBlock(t.WebModule, hasAuth)
		return content[:m[0]] + block + strings.TrimLeft(content[m[0]:m[1]], " \t\r\n") + content[m[1]:]
	}
	return fsgen.Inject(file, []fsgen.Injection{{Kind: fsgen.Replace, Fn: func(content string) string {
		if routed.MatchString(content) {
			return content
		}
		out := withPipeline(content)
		m := sseScopeMatch(out)
		if m == nil {
			return out
		}
		return out[:m[1]] + route + out[m[1]:]
	}}}, fsgen.InjectOpts{Caller: "inject_live_router"})
}
