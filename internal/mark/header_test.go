package mark

import "testing"

func TestHeader(t *testing.T) {
	cases := map[string]string{
		"def create(attrs) do\n  :ok\nend":                  "create(attrs)",
		"defp load(a, document) do\n  :ok\nend":             "load(a, document)",
		"def dock(a, domain), do: a":                        "dock(a, domain)",
		"def list(conn, %{\"a\" => a})\n    do\n  :ok\nend": "list(conn, %{\"a\" => a})",
	}
	for in, want := range cases {
		if got := Header(in); got != want {
			t.Errorf("Header(%q) = %q, want %q", in, got, want)
		}
	}
}
