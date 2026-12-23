package react

import (
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/names"
)

func liveGen() genfile.Generator {
	return genfile.Generator{
		Name: names.FromSingularSnake("room"),
		Generate: genfile.Generate{
			AppState:     "RoomStoreState",
			TsType:       "Room",
			StateSlice:   &genfile.StateSlice{Name: "roomSlice"},
			Requests:     &genfile.Requests{},
			LiveRequests: &genfile.LiveRequests{Name: "useRoomLive"},
		},
	}
}

func TestLiveReducersAddedOnce(t *testing.T) {
	g := liveGen()
	rs := reducers(g)
	if len(rs) != 4 || !strings.HasPrefix(rs[0], "mountRooms(") || !strings.HasPrefix(rs[2], "removeRooms(") || !strings.HasPrefix(rs[3], "setRoomsPage(") {
		t.Fatalf("live reducers: %q", rs)
	}
	if len(reducerTests(g)) != 4 {
		t.Fatal("live reducer tests missing")
	}
}

func TestInputForExType(t *testing.T) {
	cases := map[string]string{"array<integer>": "number_list", "array": "list", "boolean": "boolean", "json": "json", "utc_datetime": "datetime", "string": "text", "embedded": "text"}
	for ex, kind := range cases {
		if got := inputForExType(ex).kind; got != kind {
			t.Errorf("%s: %s, want %s", ex, got, kind)
		}
	}
	if got := inputAttrs("done", inputForExType("boolean")); got != "\n        type=\"checkbox\"\n        checked={!!fields.done}" {
		t.Errorf("attrs %q", got)
	}
}

func TestLiveTemplatesRender(t *testing.T) {
	g := liveGen()
	v := nameVars(g)
	v["hook"] = "useRoomLive"
	if !strings.Contains(render("live_requests", v), "export const useRoomLive = (dispatch: Dispatch)") {
		t.Fatal("live requests")
	}
	for k := range liveRest {
		v[k] = ""
	}
	v["rest_desc"] = "list and show"
	if out := render("demo_full_live", v); !strings.Contains(out, "import { useCallback } from \"react\";") {
		t.Fatal(out)
	}
}
