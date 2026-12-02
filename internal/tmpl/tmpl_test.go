package tmpl

import "testing"

func TestRender(t *testing.T) {
	got := Must("a ${x} \\${keep} \\\\ \\` b", Vars{"x": "1"})
	want := "a 1 ${keep} \\ ` b"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if _, err := Render("${missing}", Vars{}); err == nil {
		t.Fatal("expected missing value error")
	}
}
