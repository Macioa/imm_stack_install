package textutil

import (
	"reflect"
	"testing"
)

func TestClosingBracket(t *testing.T) {
	s := "a: [b: {:x, db: [:v]}, c: :d] rest"
	if got := ClosingBracket(s, 3); s[got:] != "] rest" {
		t.Fatal(got)
	}
	if ClosingBracket("[ [", 0) != -1 {
		t.Fatal("unclosed")
	}
}

func TestCommaList(t *testing.T) {
	if got := CommaList(" a, ,b ,"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatal(got)
	}
	if got := CommaList(""); len(got) != 0 {
		t.Fatal(got)
	}
}
