// Package securegen ports readers/secure_genfile, generators/secure_gen, injectors/secure_gen and
// composite/secure_gen: a secure entity's vault (encrypted Phoenix storage, single-use vault
// tokens, the vault origin app and React components that never hold a secret value).
package securegen

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/ojson"
)

// Generate mirrors SecureGenerate.
type Generate struct {
	Schema         string
	DatabaseTable  string
	Context        string
	HttpController string
	Component      string
	Test           bool
}

// Generator mirrors SecureGenerator. Validation keeps the genfile's key order (JSON.stringify).
type Generator struct {
	Name       names.Names
	App        appdata.AppData
	Target     genfile.Target
	AuthTags   []string
	Fields     []string
	Validation ojson.Object
	Generate   Generate
}

var fieldName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// secretFields: every ImmutableGlobal field is secret and must be snake_case.
func secretFields(content string) ([]string, error) {
	types := genfile.ReadAllTypes(content, genfile.TypeEquivalents(content))
	fields, bad := []string{}, []string{}
	if g := types["ImmutableGlobal"]; g != nil {
		for _, f := range g.EX {
			fields = append(fields, f.Key)
			if !fieldName.MatchString(f.Key) {
				bad = append(bad, f.Key)
			}
		}
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("secure genfile: declare at least one field in ImmutableGlobal")
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("secure genfile: field names must be snake_case: %s", strings.Join(bad, ", "))
	}
	return fields, nil
}

// RequireAuthTags ports requireAuthTags: the non-blank string tags, at least one.
func RequireAuthTags(tags any) ([]string, error) {
	list := []string{}
	if arr, ok := tags.([]any); ok {
		for _, t := range arr {
			if s, ok := t.(string); ok && strings.TrimSpace(s) != "" {
				list = append(list, s)
			}
		}
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("secure genfile: auth_tags is required (at least one tag or group)")
	}
	return list, nil
}

func requireGenerate(gen ojson.Object) (Generate, error) {
	missing := []string{}
	for _, k := range []string{"schema", "databaseTable", "context", "http_controller"} {
		if !truthy(get(gen, k)) {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return Generate{}, fmt.Errorf("secure genfile: generate needs %s", strings.Join(missing, ", "))
	}
	return Generate{
		Schema:         str(get(gen, "schema")),
		DatabaseTable:  str(get(gen, "databaseTable")),
		Context:        str(get(gen, "context")),
		HttpController: str(get(gen, "http_controller")),
		Component:      str(get(gen, "component")),
		Test:           truthy(get(gen, "test")),
	}, nil
}

// uiList reads ui as genfile does: a string or a list of strings.
func uiList(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		out := []string{}
		for _, e := range t {
			out = append(out, str(e))
		}
		return out
	}
	return nil
}

// Read ports readSecureGenFile; ok is false when no umbrella was found (AppData not found).
func Read(path string, app appdata.AppData, ok bool) (Generator, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Generator{}, err
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	logx.Log(3, "BLUE", "\nReading secure genfile: "+path)
	parsed, err := ojson.Parse([]byte(genfile.GeneratorJSON(content)))
	if err != nil {
		return Generator{}, fmt.Errorf("error parsing secure genfile: %w", err)
	}
	fields, err := secretFields(content)
	if err != nil {
		return Generator{}, err
	}
	if !ok {
		return Generator{}, fmt.Errorf("AppData not found")
	}
	rawName := str(get(parsed, "name"))
	if rawName == "" {
		return Generator{}, fmt.Errorf("secure genfile: invalid name %s", jsDisplay(get(parsed, "name")))
	}
	g := Generator{Name: names.FromSingularSnake(rawName), App: app, Fields: fields}
	if g.Target, err = genfile.GenTarget(app, str(get(parsed, "api")), str(get(parsed, "db")), uiList(get(parsed, "ui")), ""); err != nil {
		return g, err
	}
	if g.AuthTags, err = RequireAuthTags(get(parsed, "auth_tags")); err != nil {
		return g, err
	}
	g.Validation = normalize(parsed.Obj("validation")).(ojson.Object)
	gen, _ := get(parsed, "generate").(ojson.Object)
	g.Generate, err = requireGenerate(gen)
	return g, err
}

// rule is one field's validation, or an empty object.
func (g Generator) rule(field string) ojson.Object {
	r, _ := get(g.Validation, field).(ojson.Object)
	return r
}

func get(o ojson.Object, k string) any {
	for _, e := range o {
		if e.K == k {
			return e.V
		}
	}
	return nil
}

// truthy is JS truthiness for parsed JSON values.
func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case json.Number:
		f, _ := t.Float64()
		return f != 0 && !math.IsNaN(f)
	}
	return true
}

// str is a string value, or "" (the TS reads these as strings; `|| ""` defaults).
func str(v any) string {
	s, _ := v.(string)
	return s
}

// number reads a JSON number; ok is false for any other value.
func number(v any) (float64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := n.Float64()
	return f, err == nil
}

// isPositiveInt is Number.isInteger(v) && v > 0.
func isPositiveInt(v any) bool {
	f, ok := number(v)
	return ok && f > 0 && f == math.Trunc(f) && !math.IsInf(f, 0)
}

// jsNumber prints a number as JS does for the values genfiles hold.
func jsNumber(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e21 {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// normalize rewrites numbers as JSON.parse then JSON.stringify would (1.0 -> 1).
func normalize(v any) any {
	switch t := v.(type) {
	case ojson.Object:
		out := ojson.Object{}
		for _, e := range t {
			out = append(out, ojson.KV{K: e.K, V: normalize(e.V)})
		}
		return out
	case []any:
		out := []any{}
		for _, e := range t {
			out = append(out, normalize(e))
		}
		return out
	case json.Number:
		if f, ok := number(t); ok {
			return json.Number(jsNumber(f))
		}
	}
	return v
}

// jsString is JSON.stringify for a value: no HTML escaping, U+2028/2029 kept as JS does.
func jsString(v any) string {
	if o, ok := v.(ojson.Object); ok {
		return compact(o)
	}
	b := strings.Builder{}
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	s := strings.TrimSuffix(b.String(), "\n")
	return strings.NewReplacer(`\u2028`, "\u2028", `\u2029`, "\u2029").Replace(s)
}

func compact(o ojson.Object) string {
	parts := []string{}
	for _, e := range o {
		parts = append(parts, jsString(e.K)+":"+jsString(e.V))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// jsDisplay is a value in a JS template string: undefined for a missing one.
func jsDisplay(v any) string {
	if v == nil {
		return "undefined"
	}
	if s, ok := v.(string); ok {
		return s
	}
	return jsString(v)
}

// jsPretty is JSON.stringify(v, null, 2).
func jsPretty(o ojson.Object) string {
	return strings.NewReplacer(`\u2028`, "\u2028", `\u2029`, "\u2029").Replace(string(o.Marshal()))
}
