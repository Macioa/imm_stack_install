package flags

import "testing"

func TestProcessOnAndEnv(t *testing.T) {
	args := []string{"order", "-process_on", "Lambda", "-env", "prod", "-queue", "orders"}
	f := Parse(args)
	if f.ProcessOn != "lambda" || f.Env != "prod" {
		t.Fatal(f)
	}
	if got := Positional(args); len(got) != 3 || got[0] != "order" || got[1] != "-queue" {
		t.Fatal(got)
	}
}
