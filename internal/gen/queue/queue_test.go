package queue

import (
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

func TestNames(t *testing.T) {
	a := appdata.AppData{AppNameSnake: "my_app"}
	o := Opts{"emails_queue", "pub_sub"}
	if BaseName("emails_queue") != "emails" || App(a, o) != "my_app_emails_pubsub" || Module(a, o) != "MyAppEmailsPubsub" {
		t.Fatal(App(a, o), Module(a, o))
	}
}

func TestWithChildren(t *testing.T) {
	in := "    children = [\n      MyApp.Repo,\n      MyApp.PubSub\n    ]\n\n    Supervisor.start_link(children, opts)"
	want := "    children = ImmQueue.children([\n      MyApp.Repo,\n      ImmQueue,\n      MyApp.PubSub\n    ])\n\n    Supervisor.start_link(children, opts)"
	if got := WithChildren(in); got != want {
		t.Fatalf("%q", got)
	}
	noRepo := "    children = [\n      MyApp.PubSub\n    ]\n    Supervisor.start_link(children, opts)"
	if got := WithChildren(noRepo); !strings.Contains(got, "ImmQueue.children([\n      ImmQueue,\n      MyApp.PubSub\n    ])") {
		t.Fatalf("%q", got)
	}
}

func TestWithPackageEntryApp(t *testing.T) {
	cfg := "config :imm_release_manager, components: [web: :w]\nconfig :imm_dep_manager,\n  packages: [\n    my_app: [\n      {:jason, \"~> 1.2\"}\n    ]\n  ]\n"
	got := WithPackage("my_app")(cfg)
	if !strings.Contains(got, "    my_app: [\n      {:imm_queue, github: \"Macioa/imm_queue\", tag: \"v0.0.2\"},\n      {:jason") {
		t.Fatal(got)
	}
	e := WithEntry("MyApp", Opts{"emails", "queue"})(cfg)
	if !strings.Contains(e, "config :imm_release_manager, components: [web: :w]\n\n# Queues, pub-subs and logstreams: https://github.com/Macioa/imm_queue\nconfig :imm_queue,\n  oban: [repo: MyApp.Repo],\n  queues_and_streams: [\n    # [id: \"emails\", type: :queue, workers: []], # needs a worker") {
		t.Fatal(e)
	}
	if WithApp("x")("apps: [:a, :b]") != "apps: [:a, :b, :x]" {
		t.Fatal("apps")
	}
}

func TestWithBlockAfterNestedComponents(t *testing.T) {
	cfg := "config :imm_release_manager, components: [\n  web: :w,\n  a_db: {:a_db, db: [:vector]}\n]\n\nconfig :logger\n"
	got := WithEntry("MyApp", Opts{"jobs", "pub_sub"})(cfg)
	want := "config :imm_release_manager, components: [\n  web: :w,\n  a_db: {:a_db, db: [:vector]}\n]\n\n# Queues, pub-subs and logstreams: https://github.com/Macioa/imm_queue\nconfig :imm_queue,\n  oban: [repo: MyApp.Repo],\n  queues_and_streams: [\n    [id: \"jobs\", type: :pub_sub, workers: []],\n]\n\nconfig :logger\n"
	if got != want {
		t.Fatalf("%q", got)
	}
}
