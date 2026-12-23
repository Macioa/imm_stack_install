package ojson

import "testing"

func TestAsJson(t *testing.T) {
	o := Object{}
	o.SetRaw("entryPoints", []any{"."})
	o.Set("out", "<docs>")
	if got, want := AsJson(o), "{\n  \"entryPoints\": [\n    \".\"\n  ],\n  \"out\": \"<docs>\"\n}\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
