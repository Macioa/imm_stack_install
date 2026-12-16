package configpaths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReleaseConfigFile(t *testing.T) {
	dir := t.TempDir()
	if got := ReleaseConfigFile(dir, "staging"); got != EnvConfigFile(dir, "prod") {
		t.Fatalf("missing env should fall back to prod, got %s", got)
	}
	own := EnvConfigFile(dir, "staging")
	_ = os.MkdirAll(filepath.Dir(own), 0o755)
	_ = os.WriteFile(own, []byte("import Config\n"), 0o644)
	if got := ReleaseConfigFile(dir, "staging"); got != own {
		t.Fatalf("got %s want %s", got, own)
	}
	if EnvKeyFile("", "dev", "stripe") != filepath.Join(".", "config", "dev", "external_service_keys", "stripe.exs") {
		t.Fatal("EnvKeyFile")
	}
}
