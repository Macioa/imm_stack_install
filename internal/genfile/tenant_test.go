package genfile

import "testing"

func TestParseTenant(t *testing.T) {
	src := "const Immutable: ImmutableGenerator = {\n  name: \"note\",\n  tenant: true, // true: each row belongs to one account\n  generate: {},\n};\n\n/*\n PRIMITIVES\n*/"
	g, err := parseGenerator(src)
	if err != nil || !g.Tenant {
		t.Fatalf("tenant not read: %+v %v", g, err)
	}
}
