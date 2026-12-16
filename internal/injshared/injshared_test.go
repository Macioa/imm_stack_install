package injshared

import "testing"

func TestWithChild(t *testing.T) {
	in := "    children = [\n      Foo,\n    ]\n"
	got := WithChild("Bar")(in)
	if got != "    children = [\n      Bar,\n      Foo,\n    ]\n" {
		t.Fatalf("got %q", got)
	}
	if WithChild("Bar")(got) != got {
		t.Fatal("not idempotent")
	}
	q := "children = ImmQueue.children([\n  A\n])"
	if WithChild("B")(q) != "children = ImmQueue.children([\n      B,\n  A\n])" {
		t.Fatalf("queue form: %q", WithChild("B")(q))
	}
	if WithChild("B")("nothing") != "nothing" {
		t.Fatal("missing list")
	}
}

func TestWithMixDep(t *testing.T) {
	in := "  defp deps do\n    [\n      {:a, \"1\"}\n    ]"
	want := "  defp deps do\n    [\n      {:b, \"2\"},\n      {:a, \"1\"}\n    ]"
	if got := WithMixDep(`{:b, "2"}`)(in); got != want {
		t.Fatalf("got %q", got)
	}
}
