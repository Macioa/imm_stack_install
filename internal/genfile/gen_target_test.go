package genfile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

func TestApiTargetSchemaOptions(t *testing.T) {
	a := appdata.FromSnake("my_app", t.TempDir(), "postgres")
	for _, dir := range []string{"my_app_web", "my_app_order_billing"} {
		_ = os.MkdirAll(filepath.Join(a.AppDir, dir), 0o755)
	}
	_ = os.MkdirAll(filepath.Join(a.UmbrellaDir, "config"), 0o755)
	config := "import Config\n\nconfig :my_app_web,\n  generators: [timestamp_type: :utc_datetime, binary_id: true]\n\nconfig :my_app_order_billing, generators: [context_app: :my_app]\n"
	_ = os.WriteFile(filepath.Join(a.UmbrellaDir, "config/config.exs"), []byte(config), 0o644)

	web, err := ApiTarget(a, "web")
	if err != nil || web.WebModule != "MyAppWeb" || web.WebLib != "my_app_web" || web.SchemaOptions != (SchemaOptions{BinaryId: true, TimestampType: "utc_datetime"}) {
		t.Fatalf("web: %+v %v", web, err)
	}
	api, err := ApiTarget(a, "order_billing")
	if err != nil || api.WebModule != "OrderBillingWeb" || api.SchemaOptions != (SchemaOptions{TimestampType: "naive_datetime"}) {
		t.Fatalf("api: %+v %v", api, err)
	}
	if _, err := ApiTarget(a, "missing"); err == nil {
		t.Fatal("a missing API is an error")
	}
	full, err := GenTarget(a, "", "", nil, "")
	if err != nil || full.SchemaOptions != web.SchemaOptions || full.Api != "web" {
		t.Fatalf("genTarget: %+v %v", full, err)
	}
}
