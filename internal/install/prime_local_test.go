package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDropLocalDeps(t *testing.T) {
	dir := t.TempDir()
	in := "{\n  \"dependencies\": {\n    \"antd\": \"^5.29.3\",\n    \"ithibati\": \"file:../deps/ithibati\"\n  },\n  \"x\": {\n    \"a\": \"link:../a\"\n  }\n}\n"
	f := filepath.Join(dir, "package.json")
	_ = os.WriteFile(f, []byte(in), 0o644)
	if err := dropLocalDeps(dir); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(f)
	out := string(raw)
	if strings.Contains(out, "file:") || strings.Contains(out, "link:") || !strings.Contains(out, "\"antd\": \"^5.29.3\"\n") {
		t.Fatal(out)
	}
}
