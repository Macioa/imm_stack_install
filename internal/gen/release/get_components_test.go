package release

import "testing"

func TestParseComponentsPorts(t *testing.T) {
	config := "config :imm_release_manager, components: [web: :my_app_web, db: {:my_app_db, db: [:vector]}, emails_worker: :my_app_emails_worker]\n"
	runtime := "config :my_app_web, MyAppWeb.Endpoint,\n  http: [port: String.to_integer(MyApp.Settings.get(\"PORT\", \"4000\"))]\n"
	got := ParseComponents(config, runtime, t.TempDir())
	if len(got) != 3 {
		t.Fatalf("got %+v", got)
	}
	if got[0].Kind != "elixir" || got[0].Port != 4000 {
		t.Errorf("web: %+v", got[0])
	}
	if got[1].Kind != "db" || got[1].Port != 0 || len(got[1].Aspects) != 1 {
		t.Errorf("db: %+v", got[1])
	}
	if got[2].Kind != "elixir" || got[2].Port != 0 {
		t.Errorf("worker has no endpoint: %+v", got[2])
	}
	if open := ParseComponents("config :imm_release_manager, components: [web: :my_app_web", "", ""); len(open) != 0 {
		t.Errorf("unclosed list: %+v", open)
	}
}
