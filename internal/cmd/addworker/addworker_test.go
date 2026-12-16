package addworker

import "testing"

func TestExitIfBadProcessOn(t *testing.T) {
	cases := []struct {
		on, env string
		ok      bool
	}{{"", "", true}, {"lambda", "prod", true}, {"cloud_run", "stage_2", true}, {"lambda", "", false}, {"", "prod", false}, {"server", "prod", false}, {"lambda", "Prod!", false}}
	for _, c := range cases {
		if err := ExitIfBadProcessOn(c.on, c.env); (err == nil) != c.ok {
			t.Fatal(c, err)
		}
	}
}
