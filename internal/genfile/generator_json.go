package genfile

// GeneratorJSON runs getGenerator's text pipeline (readers/genfile/generator.ts) and returns the
// JSON text, for readers that decode the generator into their own types (readers/secure_genfile).
// A genfile without an Immutable generator gives "{}", as JSON.parse(str || "{}") does.
func GeneratorJSON(content string) string {
	m, _ := generatorRe.FindStringMatch(content)
	if m == nil {
		return "{}"
	}
	s := m.String()
	for _, o := range ops {
		s = apply(s, o)
	}
	if s == "" {
		return "{}"
	}
	return s
}
