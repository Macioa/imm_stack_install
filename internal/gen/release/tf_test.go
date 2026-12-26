package release

import (
	"github.com/Macioa/imm_stack_install/internal/processon"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

const queueConfig = `import Config

config :imm_release_manager,
  components: [
    web: :my_app_web,
    db: {:my_app_db, db: []},
    orders_queue: :my_app_orders_queue,
    order_worker: :my_app_order_worker
  ]

config :imm_queue,
  queues_and_streams: [
    [
      id: "orders",
      type: :queue,
      handler: :sqs,
      max_concurrency: 7,
      workers: [MyAppOrderWorker]
    ]
    # [id: "commented", workers: [MyAppOrderWorker]]
  ]
`

func queueFixture(t *testing.T, processOn string) appdata.AppData {
	dir := t.TempDir()
	web := filepath.Join(dir, "apps", "my_app_web", "lib", "my_app_web")
	_ = os.MkdirAll(web, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "apps", "my_app_web", "mix.exs"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(web, "router.ex"), nil, 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "config", "prod"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "config", "config.exs"), []byte(queueConfig), 0o644)
	prod := "import Config\n\nconfig :imm_queue,\n  process_on: [orders: :" + processOn + "]\n"
	_ = os.WriteFile(filepath.Join(dir, "config", "prod", "config.exs"), []byte(prod), 0o644)
	return appdata.FromCamel("MyApp", dir, "postgres")
}

func TestGetFunctionQueues(t *testing.T) {
	a := queueFixture(t, "lambda")
	entries := processon.GetQueueEntries(a)
	if len(entries) != 1 || entries[0].ID != "orders" || entries[0].MaxConcurrency != 7 || entries[0].Handler != "sqs" {
		t.Fatal(entries)
	}
	// staging has no config file of its own: prod's is read
	qs := GetFunctionQueues(a, "staging", GetComponents(a))
	if len(qs) != 1 || qs[0].ProcessOn != "lambda" || qs[0].Queue == nil || qs[0].Queue.Name != "orders_queue" || len(qs[0].WorkerComponents) != 1 {
		t.Fatal(qs)
	}
	if qs := GetFunctionQueues(queueFixture(t, "server"), "prod", GetComponents(a)); len(qs) != 0 {
		t.Fatal(qs)
	}
}

func tf(t *testing.T, a appdata.AppData, cloud string, names ...string) string {
	return tfEnv(t, a, "prod", cloud, names...)
}

func tfEnv(t *testing.T, a appdata.AppData, env, cloud string, names ...string) string {
	r := Release{Env: env, Components: namedOrAllButMobile(GetComponents(a), names)}
	out := providers[cloud](a, r, ReleaseName(r))
	if strings.Contains(out, "${") && !strings.Contains(out, "${var.") {
		t.Fatal(out)
	}
	return out
}

func TestTerraformAwsLambda(t *testing.T) {
	a := queueFixture(t, "lambda")
	out := tf(t, a, "aws")
	for _, want := range []string{
		`resource "aws_sqs_queue" "orders" {`,
		`resource "aws_lambda_function" "order_worker" {`,
		`reserved_concurrent_executions = var.order_worker_max_concurrency`,
		`resource "infisical_secret" "release" {`,
		`depends_on = [aws_cloudwatch_log_group.order_worker, aws_iam_role_policy_attachment.order_worker_sqs, infisical_secret.release]`,
		`APP_ENV                 = "prod"`,
		`resource "aws_db_proxy" "my_app_db" {`,
		`resource "aws_iam_role_policy" "publish_orders" {`,
		`default = 7`,
		`variable "ingress_cidrs" {`,
	} {
		if !strings.Contains(out, want) {
			t.Fatal(want, "\n", out)
		}
	}
	// Prod containers read their databases from Infisical; every other env gets them as env vars
	if strings.Contains(out, "DATABASE_POOL_SIZE") {
		t.Fatal("prod env holds database settings")
	}
	// staging has no config file of its own: prod's process_on is read
	staging := tfEnv(t, a, "staging", "aws")
	if !strings.Contains(staging, `MY_APP_DATABASE_POOL_SIZE = "2"`) || strings.Contains(staging, "infisical_secret.release") {
		t.Fatal(staging)
	}
	if strings.Contains(out, `resource "aws_ecs_service" "order_worker"`) {
		t.Fatal("the lambda worker is also a server")
	}
	// A release of the worker alone looks the queue up
	alone := tf(t, a, "aws", "order_worker")
	if !strings.Contains(alone, `data "aws_sqs_queue" "orders" {`) || strings.Contains(alone, "aws_ecs_cluster") {
		t.Fatal(alone)
	}
	if w := QueueWarnings(a, Release{Env: "prod", Components: namedOrAllButMobile(GetComponents(a), []string{"order_worker"})}, "aws"); len(w) != 1 || !strings.Contains(w[0], "first apply a release holding orders_queue") {
		t.Fatal(w)
	}
}

func TestTerraformGcpCloudRun(t *testing.T) {
	a := queueFixture(t, "cloud_run")
	out := tf(t, a, "gcp")
	for _, want := range []string{
		`resource "google_pubsub_topic" "orders" {`,
		`resource "google_pubsub_subscription" "order_worker" {`,
		`  name                 = "orders"`,
		`max_instance_count = var.order_worker_max_concurrency`,
		`service_account = google_service_account.web_sa.email`,
		`resource "google_pubsub_topic_iam_member" "orders_web_publish" {`,
		`ingress  = "INGRESS_TRAFFIC_INTERNAL_ONLY"`,
		`password = local.db_passwords["my_app_db"]`,
	} {
		if !strings.Contains(out, want) {
			t.Fatal(want, "\n", out)
		}
	}
	if w := QueueWarnings(a, Release{Env: "prod", Components: GetComponents(a)}, "aws"); len(w) != 1 || !strings.Contains(w[0], "needs -cloud gcp, not aws") {
		t.Fatal(w)
	}
}

func TestTerraformAzure(t *testing.T) {
	out := tf(t, queueFixture(t, "lambda"), "azure")
	if !strings.Contains(out, `resource "azurerm_postgresql_flexible_server" "my_app_db" {`) || strings.Contains(out, "secret_key_base") {
		t.Fatal(out)
	}
}

func TestTfvars(t *testing.T) {
	a := queueFixture(t, "lambda")
	r := Release{Env: "prod", Components: namedOrAllButMobile(GetComponents(a), nil)}
	got := tfvars(a, r, "aws")
	if !strings.HasPrefix(got, "# prod__web-db-orders_queue-order_worker__aws: plain values") || !strings.Contains(got, "# order_worker_max_concurrency = 7\n") {
		t.Fatal(got)
	}
	az := tfvars(a, r, "azure")
	if !strings.Contains(az, "<PREFIX>_DATABASE_PASSWORD in the Infisical project") || !strings.Contains(az, "all of them from this project (required)") {
		t.Fatal(az)
	}
}

func TestReleaseResource(t *testing.T) {
	a := queueFixture(t, "lambda")
	long := Release{Env: "production", Components: []Component{{Name: "a_very_long_component_name"}, {Name: "another_long_one"}}}
	if got := releaseResource(a, long); len(got) != 45 || !strings.HasPrefix(got, "production-my-app-a-very-long-componen-") {
		t.Fatal(got)
	}
	if got := accountId("p", "w"); got != "p-w000" {
		t.Fatal(got)
	}
}

func TestForceRewritesMainTfAlone(t *testing.T) {
	a := queueFixture(t, "lambda")
	o := Opts{Names: []string{"web"}, Cloud: "aws", Platform: "android"}
	first, err := Run(a, "prod", o)
	if err != nil || len(first.Files) != 3 {
		t.Fatal(err, first)
	}
	for _, f := range first.Files {
		_ = os.WriteFile(f, []byte("edited"), 0o644)
	}
	if again, _ := Run(a, "prod", o); len(again.Files) != 0 {
		t.Fatal(again.Files)
	}
	o.Force = true
	forced, err := Run(a, "prod", o)
	if err != nil || len(forced.Files) != 1 || filepath.Base(forced.Files[0]) != "main.tf" {
		t.Fatal(err, forced.Files)
	}
	if raw, _ := os.ReadFile(forced.Files[0]); string(raw) == "edited" {
		t.Fatal("main.tf was left as it was")
	}
}

func TestPublicNeedsAnEndpoint(t *testing.T) {
	a := queueFixture(t, "lambda")
	res, _ := Run(a, "prod", Opts{Names: []string{"order_worker"}, Cloud: "aws", Platform: "android", IsPublic: true})
	if res.Error != "-public opens APIs and UIs, and this release has none." {
		t.Fatal(res)
	}
}

func TestEmptyReleaseWritesNothing(t *testing.T) {
	a := queueFixture(t, "lambda")
	res, err := Run(a, "prod", Opts{Names: []string{"nope"}, Cloud: "aws", Platform: "android"})
	if err != nil || len(res.Files) != 0 || len(res.Release.Components) != 0 {
		t.Fatal(err, res)
	}
	if _, err := os.Stat(a.BuildDir); !os.IsNotExist(err) {
		t.Fatal("wrote", a.BuildDir)
	}
}
