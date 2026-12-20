package commands

import (
	"strings"
	"testing"
)

func TestHelpSpellingsSucceed(t *testing.T) {
	for _, flag := range []string{"-help", "--help", "-h"} {
		if err := Dispatch(flag, nil); err != nil {
			t.Fatalf("%s: %v", flag, err)
		}
	}
}

func TestUnknownCommandStillFails(t *testing.T) {
	if err := Dispatch("-nope", nil); err == nil || !strings.Contains(err.Error(), "unknown command -nope") {
		t.Fatal(err)
	}
}
