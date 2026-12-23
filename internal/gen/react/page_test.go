package react

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/genfile"
)

// An entity with requests keeps its list's page details: the reducer and selector it did not list.
func TestPageReducerAndSelectorNeedRequests(t *testing.T) {
	g := liveGen()
	g.Generate.LiveRequests = nil
	g.Generate.StateSlice.Selectors = []string{"selectRooms = (state: GenericAppState)"}
	if rs := reducers(g); len(rs) != 1 || rs[0] != "setRoomsPage(state: RoomStoreState, action: PayloadAction<PageMeta | null>) {\n          state.roomsPage = action.payload;\n        }" {
		t.Fatalf("reducers: %q", rs)
	}
	ss := selectors(g)
	if len(ss) != 2 || ss[1] != "const selectRoomsPage = (state: GenericAppState) => state.RoomStore.roomsPage;" {
		t.Fatalf("selectors: %q", ss)
	}
	wantReducerTest := "it(\"setRoomsPage keeps the page details\", () => {\n" +
		"  const page = { page_number: 2, page_size: 100, total_entries: 250, total_pages: 3 },\n" +
		"    state = roomSlice.reducer(initialRoomStoreStateState, setRoomsPage(page));\n  expect(state.roomsPage).toEqual(page);\n});"
	if rt := reducerTests(g); len(rt) != 1 || rt[0] != wantReducerTest {
		t.Fatalf("reducer tests: %q", rt)
	}
	wantSelectorTest := "it(\"selectRoomsPage\", () => {\n" +
		"  const page = { page_number: 2, page_size: 100, total_entries: 250, total_pages: 3 },\n" +
		"    state = roomSlice.reducer(initialRoomStoreStateState, setRoomsPage(page));\n  expect(selectRoomsPage({ RoomStore: state })).toEqual(page);\n});"
	if st := selectorTests(g); len(st) != 2 || st[1] != wantSelectorTest {
		t.Fatalf("selector tests: %q", st)
	}

	// Listed already: not added twice
	g.Generate.StateSlice.Reducers = []string{"setRoomsPage(state: RoomStoreState, action: PayloadAction<PageMeta | null>"}
	g.Generate.StateSlice.Selectors = []string{"selectRoomsPage = (state: GenericAppState)"}
	if len(reducers(g)) != 1 || len(selectors(g)) != 1 {
		t.Fatal("a listed page reducer or selector is not added again")
	}

	g.Generate.Requests = nil
	g.Generate.StateSlice = &genfile.StateSlice{Name: "roomSlice"}
	if len(reducers(g)) != 0 || len(selectors(g)) != 0 {
		t.Fatal("no requests, no page state")
	}
}

func TestGenEntityStorePageState(t *testing.T) {
	types := genfile.Types{
		"AppState":        &genfile.TypeDict{TS: []genfile.Field{{Key: "rooms", Value: "Room[]"}}},
		"InitialAppState": &genfile.TypeDict{TS: []genfile.Field{{Key: "rooms", Value: "[]"}}},
	}
	for _, paged := range []bool{true, false} {
		g := liveGen()
		g.App.LibDir = t.TempDir()
		g.Generate.LiveRequests = nil
		if !paged {
			g.Generate.Requests = nil
		}
		if err := GenEntityStore(g, types); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(filepath.Join(g.App.LibDir, "lib/typescript/state/Room.tsx"))
		out := string(raw)
		for _, want := range []string{
			"import type { PayloadAction } from \"@reduxjs/toolkit\";\nimport type { PageMeta } from \"../requests\";\n",
			"interface RoomStoreState {rooms: Room[];\nroomsPage: PageMeta | null}",
			"const initialRoomStoreStateState: RoomStoreState = {rooms: [],\nroomsPage: null}",
			"const { setRoomsPage } = roomSlice.actions",
			"export { initialRoomStoreStateState, RoomReducer, selectRoomsPage }",
		} {
			if strings.Contains(out, want) != paged {
				t.Fatalf("paged=%v, %q:\n%s", paged, want, out)
			}
		}
		if !paged && !strings.Contains(out, "import type { PayloadAction } from \"@reduxjs/toolkit\";\n\n\n\nimport type { EntityReadProps") {
			t.Fatalf("imports without paging:\n%s", out)
		}
	}
}

func TestGenEntityRequestsPaging(t *testing.T) {
	g := liveGen()
	g.App.LibDir = t.TempDir()
	file, err := GenEntityRequests(g)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	out := string(raw)
	for _, want := range []string{
		"import { Request, dispatchSingle, pageOf } from \"./index\";\nimport type { PageQuery } from \"./index\";\n" +
			"import { setRoom, setRooms, setRoomsPage } from \"../state/Room\";\n",
		"const requestRooms = (dispatch: Dispatch, query?: PageQuery) => \n    Request.API({ \n      name: \"fetchRooms\",\n      route: `room`,\n      query,\n" +
			"      callback: (res: any) => {\n        dispatch(setRooms(res.data));\n        dispatch(setRoomsPage(pageOf(res)));\n      },\n    }, dispatch) as Promise<RoomResponse>;",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("requests lack %q:\n%s", want, out)
		}
	}
}

func TestFullDemoHasPager(t *testing.T) {
	out := render("demo_full", nameVars(liveGen()))
	for _, want := range []string{
		"import { Pager } from \"../pager\";\n",
		"    page = useSelector(selectRoomsPage),\n    currentPage = page ? { page: page.page_number } : undefined,\n",
		"      runRequest(request.then(() => requestRooms(dispatch, currentPage))),\n    onPage = (pageNumber: number) => runRequest(requestRooms(dispatch, { page: pageNumber })),\n",
		"        <Pager page={page} label=\"Rooms\" onPage={onPage} />\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("demo lacks %q:\n%s", want, out)
		}
	}
}
