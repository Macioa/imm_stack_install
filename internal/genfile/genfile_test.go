package genfile

import (
	"strings"
	"testing"
)

func TestParseGeneratorTargets(t *testing.T) {
	src := "const Immutable: ImmutableGenerator = {\r\n  name: \"order\",\r\n  api: \"\", // web API\r\n  ui: [\"admin\", \"driver\"],\r\n  generate: {\r\n    http_controller: {\r\n      name: \"OrderController\",\r\n      auth_tags: [\"billing:read\", \"admin\"],\r\n      routes: [\r\n        'show(conn, %{\"id\" => id})',\r\n      ],\r\n    },\r\n  },\r\n};\r\n\r\n/*\r\n *** PRIMITIVES\r\n"
	g, err := parseGenerator(strings.ReplaceAll(src, "\r\n", "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if g.RawName != "order" || len(g.Ui) != 2 || g.Ui[1] != "driver" {
		t.Fatalf("bad generator %+v", g)
	}
	c := g.Generate.HttpController
	if len(c.AuthTags) != 2 || c.AuthTags[0] != "billing:read" || c.Routes[0] != `show(conn, %{"id" => id})` {
		t.Fatalf("bad controller %+v", c)
	}
}
