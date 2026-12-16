package ui

import "testing"

func TestWithComponent(t *testing.T) {
	in := "config :imm_release_manager, components: [web: :a_web, ui: :a_ui]\n"
	want := "config :imm_release_manager, components: [web: :a_web, ui: :a_ui, admin_ui: :a_admin_ui]\n"
	if got := withComponent("admin_ui", "a_admin_ui", ":a_admin_ui")(in); got != want {
		t.Fatalf("got %q", got)
	}
	if got := withComponent("ui", "a_ui", ":a_ui")(in); got != in {
		t.Fatalf("dup added: %q", got)
	}
}

func TestUiActionDoc(t *testing.T) {
	want := "  @doc \"Serves the shop_ui UI: its built index.html, a redirect to its own server, or 404.\"\n  def shop_ui(conn, _params), do: serve_ui(conn, \"shop_ui\")\n"
	if got := uiAction("shop_ui", "shop_ui"); got != want {
		t.Fatalf("got %q", got)
	}
}
