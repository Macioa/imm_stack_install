package processon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

type comp struct{ name, app string }

func write(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFunctionQueues(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "config", "config.exs"), `config :imm_queue,
  oban: [repo: MyApp.Repo],
  queues_and_streams: [
    [id: "orders", type: :queue, max_concurrency: 4, workers: [MyAppOrderWorker, MyAppShipWorker]],
    # [id: "later", type: :queue, workers: []], # needs a worker
    [id: "events",
     type: :pub_sub, workers: [MyAppEventWorker]],
]
config :imm_queue, process_on: [events: :cloud_run]
`)
	write(t, filepath.Join(dir, "config", "prod", "config.exs"), "config :imm_queue, process_on: [orders: :lambda, \"events\": :server]\n")
	a := appdata.AppData{UmbrellaDir: dir}
	entries := GetQueueEntries(a)
	if len(entries) != 2 || entries[0].MaxConcurrency != 4 || len(entries[0].WorkerModules) != 2 || entries[1].Type != "pub_sub" || entries[1].MaxConcurrency != DefaultMaxConcurrency {
		t.Fatalf("%+v", entries)
	}
	on := GetProcessOn(a, "staging")
	if on["orders"] != "lambda" || on["events"] != "server" {
		t.Fatal(on)
	}
	comps := []comp{{"orders_queue", "my_app_orders_queue"}, {"order_worker", "my_app_order_worker"}, {"web", "my_app_web"}}
	fq := FunctionQueues(a, "prod", comps, func(c comp) (string, string) { return c.name, c.app })
	if len(fq) != 1 || fq[0].ID != "orders" || fq[0].Queue == nil || fq[0].Queue.app != "my_app_orders_queue" || len(fq[0].WorkerComponents) != 1 {
		t.Fatalf("%+v", fq)
	}
}
