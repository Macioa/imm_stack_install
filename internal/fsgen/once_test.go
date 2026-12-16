package fsgen

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClosingBracket(t *testing.T) {
	if got := ClosingBracket("[db: []]", 0); got != 7 {
		t.Fatalf("got %d", got)
	}
	if got := ClosingBracket("x [a, [b]", 2); got != -1 {
		t.Fatalf("got %d", got)
	}
}

func TestEditOnceAndAppendOnce(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.exs")
	_ = os.WriteFile(file, []byte("config :my_app,\n  a: 1\n\n"), 0o644)
	if _, err := EditOnce(file, "b:", `config :my_app,`, "", func(m string) string { return m + "\n  b: 2," }, "t"); err != nil {
		t.Fatal(err)
	}
	if _, err := EditOnce(file, "b:", `nope`, "", func(m string) string { return m }, "t"); err != nil {
		t.Fatal("marker present must skip before anchor check")
	}
	if _, err := EditOnce(file, "zz", `nope`, "", func(m string) string { return m }, "t"); err == nil {
		t.Fatal("missing anchor must error")
	}
	if _, err := AppendOnce(file, "# tail", "# tail\n", "t"); err != nil {
		t.Fatal(err)
	}
	_, _ = AppendOnce(file, "# tail", "# tail\n", "t")
	if got := ReadIfExists(file); got != "config :my_app,\n  b: 2,\n  a: 1\n# tail\n" {
		t.Fatalf("got %q", got)
	}
	if r, _ := EditOnceIfPresent(file+".missing", "m", "a", "", func(s string) string { return s }, "t"); len(r) != 0 {
		t.Fatal("missing file")
	}
	if ReadIfExists(file+".missing") != "" {
		t.Fatal("ReadIfExists")
	}
}
