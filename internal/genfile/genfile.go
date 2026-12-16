// Package genfile ports readers/genfile: it reads a .genfile_<name>.ts into a generator and its types.
package genfile

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/dlclark/regexp2"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/names"
)

type Controller struct {
	Name     string   `json:"name"`
	Routes   []string `json:"routes"`
	AuthTags []string `json:"auth_tags"`
}

type Context struct {
	Name         string   `json:"name"`
	ApiFunctions []string `json:"apiFunctions"`
}

type StateSlice struct {
	Name      string   `json:"name"`
	Reducers  []string `json:"reducers"`
	Selectors []string `json:"selectors"`
}

type Requests struct {
	RequestFunctions []string `json:"requestFunctions"`
}

// Live ports ImmutableLive: what each context broadcast does to the list.
type Live struct {
	AuthTags []string `json:"auth_tags"`
	Created  string   `json:"created"`
	Updated  string   `json:"updated"`
	Deleted  string   `json:"deleted"`
}

// LiveRequests ports ImmutableLiveRequests.
type LiveRequests struct {
	Name string `json:"name"`
}

type Generate struct {
	Requests          *Requests     `json:"requests"`
	StateSlice        *StateSlice   `json:"stateSlice"`
	HttpController    *Controller   `json:"http_controller"`
	ChannelController string        `json:"channel_controller"`
	Context           *Context      `json:"context"`
	DatabaseTable     string        `json:"databaseTable"`
	Schema            string        `json:"schema"`
	TsType            string        `json:"tstype"`
	AppState          string        `json:"appstate"`
	Factory           bool          `json:"factory"`
	Test              bool          `json:"test"`
	DemoComponents    bool          `json:"demoComponents"`
	Live              *Live         `json:"live"`
	LiveRequests      *LiveRequests `json:"liveRequests"`
}

// Generator is ImmutableGenerator: the parsed genfile plus names and AppData.
type Generator struct {
	RawName  string          `json:"name"`
	Api      string          `json:"api"`
	Db       string          `json:"db"`
	Tenant   bool            `json:"tenant"`
	Ui       StringList      `json:"ui"`
	UiPath   string          `json:"ui_path"` // legacy: one UI dir
	Generate Generate        `json:"generate"`
	Name     names.Names     `json:"-"`
	App      appdata.AppData `json:"-"`
	Target   Target          `json:"-"`
}

// StringList is ui: a string or a list of strings.
type StringList []string

func (l *StringList) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*l = StringList{one}
		return nil
	}
	var many []string
	err := json.Unmarshal(b, &many)
	*l = many
	return err
}

// Read ports readGenFile.
func Read(path string, app appdata.AppData) (Generator, Types, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Generator{}, nil, err
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	dict := TypeEquivalents(content)
	g, err := parseGenerator(content)
	if err != nil {
		return g, nil, err
	}
	g.Name = names.FromSingularSnake(g.RawName)
	g.App = app
	if g.Target, err = GenTarget(app, g.Api, g.Db, g.Ui, g.UiPath); err != nil {
		return g, nil, err
	}
	return g, ReadAllTypes(content, dict), nil
}

type op struct {
	pattern, flags, repl string
	fn                   func(m regexp2.Match) string
}

// The getGenerator pipeline, turning the TS object literal into JSON.
var ops = []op{
	{pattern: `^([ \t]{0,100})(\w+):`, flags: "gm", repl: "$1Q_HLD$2Q_HLD:"},
	{pattern: `^\s{0,999}\/\/.*\n`, flags: "g", repl: ""},
	{pattern: `\/\/.*(?=\n)`, flags: "g", repl: ""},
	{pattern: `,(?=[\s\n]+[\}\]])`, flags: "gs", repl: ""},
	{pattern: `\\`, flags: "g", repl: `\\\\`},
	{pattern: "(['`\\\"])(.*)(\\\".*\\\")(.*)(['`\\\"])", flags: "g", fn: escapeInner},
	{pattern: "[\\'\\`]", flags: "g", repl: `"`},
	{pattern: `Q_HLD`, flags: "g", repl: `"`},
	{pattern: `(?<=\})[;\/\s\n\*]+$`, flags: "", repl: ""},
}

var generatorRe = fsgen.MustRe(`(?<=const\s+Immutable:\s+ImmutableGenerator\s+=\s+)[\s\S]*?(?=[\s\n\*;]+PRIMITIVES)`, "")

func parseGenerator(content string) (Generator, error) {
	var g Generator
	m, _ := generatorRe.FindStringMatch(content)
	if m == nil {
		return g, fmt.Errorf("generator not found in genfile")
	}
	s := m.String()
	for _, o := range ops {
		s = apply(s, o)
	}
	if err := json.Unmarshal([]byte(s), &g); err != nil {
		return g, fmt.Errorf("error parsing generator file: %w\n%s", err, s)
	}
	return g, nil
}

func apply(s string, o op) string {
	re := fsgen.MustRe(o.pattern, o.flags)
	count := 1
	if strings.Contains(o.flags, "g") {
		count = -1
	}
	if o.fn != nil {
		out, _ := re.ReplaceFunc(s, func(m regexp2.Match) string { return o.fn(m) }, -1, count)
		return out
	}
	return fsgen.JSReplace(re, o.flags, s, o.repl)
}

var plainList = regexp.MustCompile(`^"[^"]*"(\s*,\s*"[^"]*")+$`)

// escapeInner escapes double quotes inside a quoted string that opens and closes with the same quote.
func escapeInner(m regexp2.Match) string {
	g := func(i int) string { return m.GroupByNumber(i).String() }
	// A list of plain strings on one line ("a", "b") has no quotes inside a string
	if plainList.MatchString(m.String()) {
		return m.String()
	}
	inner := g(3)
	if g(1) == g(5) {
		inner = strings.ReplaceAll(inner, `"`, `\"`)
	}
	return g(1) + g(2) + inner + g(4) + g(5)
}
