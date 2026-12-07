package components

import (
	"strings"
	"testing"
)

const cfg = "import Config\n\nconfig :imm_release_manager, components: [web: :my_web, db: {:my_db, db: []}]\n\nconfig :imm_dep_manager,\n  packages: [\n    my: [\n      {:jason, \"~> 1.2\"}\n    ]\n  ]\n"

func TestWithComponent(t *testing.T) {
	got := WithComponent("emails_queue", "my_emails_queue", "")(cfg)
	if !strings.Contains(got, "db: {:my_db, db: []}, emails_queue: :my_emails_queue]") {
		t.Fatal(got)
	}
	if WithComponent("emails_queue", "my_emails_queue", "")(got) != got {
		t.Fatal("not idempotent")
	}
	if !strings.Contains(WithComponent("events_db", "my_events_db", "{:my_events_db, db: [:vector]}")(cfg), "events_db: {:my_events_db, db: [:vector]}]") {
		t.Fatal("value")
	}
}

func TestComponentsList(t *testing.T) {
	m := entryRe.FindAllStringSubmatch(componentsList(cfg), -1)
	if len(m) != 2 || m[0][1] != "web" || m[1][3] != "my_db" {
		t.Fatal(m)
	}
}

func TestMoveOutIn(t *testing.T) {
	mix := "  defp deps do\n    [\n      # json\n      {:jason, \"~> 1.2\"},\n      {:my, in_umbrella: true},\n      {:req, \"~> 0.5\"}\n    ]\n  end\n"
	moved := []group{}
	out := moveOut(&moved, "my_web")(mix)
	want := "  defp deps do\n    [\n      {:my, in_umbrella: true},\n      " + ImmLibDep("imm_dep_manager") + "\n    ]\n  end\n"
	if out != want {
		t.Fatalf("%q", out)
	}
	conf := moveIn(moved)(cfg)
	if !strings.Contains(conf, "    my_web: [\n      # json\n      {:jason, \"~> 1.2\"},\n      {:req, \"~> 0.5\"}\n    ]\n  ]") {
		t.Fatal(conf)
	}
	moved2 := []group{{"my", []entry{{nil, `{:jason, "~> 1.2"}`}, {nil, `{:imm_queue, github: "x"}`}}}}
	if c := moveIn(moved2)(cfg); strings.Count(c, ":jason") != 1 || !strings.Contains(c, ":imm_queue") {
		t.Fatal(c)
	}
}
