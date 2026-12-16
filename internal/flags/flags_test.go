package flags

import (
	"reflect"
	"testing"
)

func TestProcessOnEnv(t *testing.T) {
	args := []string{"order", "-queue", "orders", "-process_on", " Lambda ", "-env", "PROD", "-quick"}
	f := Parse(args)
	if f.ProcessOn != "lambda" || f.Env != "prod" || !f.Quick {
		t.Fatalf("%+v", f)
	}
	if got := Positional(args); !reflect.DeepEqual(got, []string{"order", "-queue", "orders"}) {
		t.Fatalf("%v", got)
	}
}

func TestCommaList(t *testing.T) {
	if got := CommaList("claude, cursor,"); !reflect.DeepEqual(got, []string{"claude", "cursor"}) {
		t.Fatalf("%v", got)
	}
	if got := Parse([]string{"-agents", "Claude, ,Cursor"}).Agents; !reflect.DeepEqual(got, []string{"claude", "cursor"}) {
		t.Fatalf("%v", got)
	}
}
