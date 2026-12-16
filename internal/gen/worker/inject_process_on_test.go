package worker

import "testing"

func TestWithProcessOn(t *testing.T) {
	o := ProcessOnOpts{Queue: "orders", ProcessOn: "lambda", Env: "prod"}
	added := WithProcessOn(o)("import Config\n\n")
	want := "import Config\n\n# Where the queue's workers run in this env; a queue not listed runs on the server\nconfig :imm_queue, process_on: [orders: :lambda]\n"
	if added != want {
		t.Fatalf("%q", added)
	}
	if WithProcessOn(o)(added) != added {
		t.Fatal("not idempotent")
	}
	moved := WithProcessOn(ProcessOnOpts{Queue: "orders", ProcessOn: "cloud_run"})(added)
	if moved != "import Config\n\n# Where the queue's workers run in this env; a queue not listed runs on the server\nconfig :imm_queue, process_on: [orders: :cloud_run]\n" {
		t.Fatalf("%q", moved)
	}
	merged := WithProcessOn(ProcessOnOpts{Queue: "mailer", ProcessOn: "lambda"})("config :imm_queue, process_on: [\"orders\": :lambda]\n")
	if merged != "config :imm_queue, process_on: [\"orders\": :lambda, mailer: :lambda]\n" {
		t.Fatalf("%q", merged)
	}
}
