package components

import "regexp"

// ReplaceFirst mirrors JS content.replace(/re/, template) without the g flag: only the first
// match is replaced. The template uses Go's ${1} syntax.
func ReplaceFirst(re *regexp.Regexp, content, template string) string {
	m := re.FindStringSubmatchIndex(content)
	if m == nil {
		return content
	}
	return content[:m[0]] + string(re.ExpandString(nil, template, content, m)) + content[m[1]:]
}

// ReplaceFirstFunc mirrors JS content.replace(/re/, (match, ...groups) => ...) without the g flag.
func ReplaceFirstFunc(re *regexp.Regexp, content string, fn func(groups []string) string) string {
	m := re.FindStringSubmatchIndex(content)
	if m == nil {
		return content
	}
	groups := make([]string, len(m)/2)
	for i := range groups {
		if m[2*i] >= 0 {
			groups[i] = content[m[2*i]:m[2*i+1]]
		}
	}
	return content[:m[0]] + fn(groups) + content[m[1]:]
}
