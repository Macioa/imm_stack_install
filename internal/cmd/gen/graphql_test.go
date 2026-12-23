package gen

import (
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/names"
)

func TestSyncGraphqlNamesTheEntity(t *testing.T) {
	keep := SyncGraphqlEntity
	defer func() { SyncGraphqlEntity = keep }()
	got := []string{}
	SyncGraphqlEntity = func(_ appdata.AppData, api, schema string) error {
		got = append(got, api, schema)
		return nil
	}
	g := genfile.Generator{Name: names.FromSingularSnake("order_item")}
	g.App.AppNameCamel = "MyApp"
	g.Target.Api = "billing"
	if err := syncGraphql(g); err != nil || len(got) != 2 || got[0] != "billing" || got[1] != "MyApp.OrderItem" {
		t.Fatalf("got %v %v", got, err)
	}
}
