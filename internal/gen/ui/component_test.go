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
