// Package names ports utils/string.ts and the app name helpers in readers/get_app_data.ts.
package names

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"

	pluralize "github.com/gertd/go-pluralize"
)

var plural = pluralize.NewClient()

type Names struct {
	SingleSnake      string
	PluralSnake      string
	SingleLowerCamel string
	SingleUpperCamel string
	SingleCAPS       string
	PluralLowerCamel string
	PluralUpperCamel string
	SingleChar       string
}

func FromSingularSnake(s string) Names {
	pluralSnake := PluralizeSnake(s)
	upper := ToUpperCamel(s)
	pluralUpper := ToUpperCamel(pluralSnake)
	return Names{
		SingleSnake:      s,
		PluralSnake:      pluralSnake,
		SingleLowerCamel: ToLowerCamel(upper),
		SingleUpperCamel: upper,
		SingleCAPS:       strings.ToUpper(s),
		PluralLowerCamel: ToLowerCamel(pluralUpper),
		PluralUpperCamel: pluralUpper,
		SingleChar:       s[:min(1, len(s))],
	}
}

func PluralizeSnake(s string) string {
	parts := strings.Split(s, "_")
	last := len(parts) - 1
	parts[last] = plural.Plural(parts[last])
	return strings.Join(parts, "_")
}

func ToUpperCamel(snake string) string {
	parts := strings.Split(snake, "_")
	for i, w := range parts {
		if w != "" {
			parts[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(parts, "")
}

func ToLowerCamel(upper string) string {
	if upper == "" {
		return upper
	}
	return strings.ToLower(upper[:1]) + upper[1:]
}

var upperRe = regexp.MustCompile(`([A-Z])`)

var camelizeRe = regexp.MustCompile(`(^|_)([a-z0-9])`)

// Camelize ports camelize: as Elixir's Macro.camelize, order_items -> OrderItems.
func Camelize(snake string) string {
	return camelizeRe.ReplaceAllStringFunc(snake, func(m string) string {
		return strings.ToUpper(strings.TrimPrefix(m, "_"))
	})
}

// CamelToSnake ports camelToSnake (and getNames): a module's file name, "OrderItems" -> "order_items".
func CamelToSnake(camel string) string {
	s := strings.ToLower(upperRe.ReplaceAllString(camel, "_$1"))
	return strings.TrimPrefix(s, "_")
}

var projectStrip = regexp.MustCompile(`[^a-z0-9_]`)
var projectSep = regexp.MustCompile(`[\s-]`)

// ProjectName mirrors immutable_init's argument cleanup.
func ProjectName(arg string) string {
	return projectStrip.ReplaceAllString(projectSep.ReplaceAllString(strings.ToLower(arg), "_"), "")
}

// ToCAPS: a snake name in capitals as typed, not singularized: auth_db -> AUTH_DB.
// ShortName ports shortName: a name cut to the length a cloud takes, ending in a hash of the whole so
// no two are the same.
func ShortName(full string, max int) string {
	if len(full) <= max {
		return full
	}
	sum := sha256.Sum256([]byte(full))
	return strings.TrimRight(full[:max-7], "-") + "-" + hex.EncodeToString(sum[:])[:6]
}

func ToCAPS(snake string) string { return strings.ToUpper(snake) }

// ToCleanSnake: a user-typed name as snake case (lower case, spaces and dashes to _, anything else dropped).
func ToCleanSnake(raw string) string { return ProjectName(raw) }
