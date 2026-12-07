package components

import (
	"fmt"
	"regexp"
	"strings"
)

var snakeStrip = regexp.MustCompile(`[^a-z0-9_]`)

// ToSnakeName ports utils/command.ts toSnakeName: lowercase letters, digits and underscores.
func ToSnakeName(arg string) string { return snakeStrip.ReplaceAllString(strings.ToLower(arg), "") }

// Usage ports exitWithUsage's message as an error.
func Usage(lines []string) error { return fmt.Errorf("%s", strings.Join(lines, "\n")) }
