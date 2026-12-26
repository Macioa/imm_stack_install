package textutil

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// testdata/config_templates.golden holds what the TS templates of utils/cors.ts and
// utils/security_headers.ts render for my_app / MyApp, in this order.
func TestConfigTemplatesMatchTS(t *testing.T) {
	raw, err := os.ReadFile("testdata/config_templates.golden")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n=====\n")
	got := []string{
		DevCorsConfig("my_app", false),
		DevCorsConfig("my_app", true),
		RuntimeCorsConfig("my_app", "MyApp"),
		SecurityHeadersConfig("my_app"),
		RelaxedSecurityHeadersConfig("my_app"),
		RuntimeSecurityHeadersConfig("my_app", "MyApp"),
	}
	if len(want) != len(got) {
		t.Fatalf("golden has %d templates, want %d", len(want), len(got))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("template %d:\n got %q\nwant %q", i, got[i], want[i])
		}
	}
}

func TestDevCorsConfigMobile(t *testing.T) {
	if !strings.Contains(DevCorsConfig("my_app", true), "4300, 8081 | Enum.to_list(5173..5183)]") {
		t.Fatal("mobile adds the Expo port")
	}
	if strings.Contains(DevCorsConfig("my_app", false), "8081") {
		t.Fatal("no Expo port without mobile")
	}
}

func TestMigrationTimestamp(t *testing.T) {
	if got := MigrationTimestamp(t.TempDir()); !regexp.MustCompile(`^\d{14}$`).MatchString(got) {
		t.Fatalf("got %q", got)
	}
}
