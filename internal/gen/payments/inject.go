package payments

// Ports injectors/add_payments/index.ts. Webhooks arrive at /pay/webhooks/<provider>/<master
// account id>, signed by the provider. They need the raw body, so their plug goes before
// Plug.Parsers. The other routes are signed in with an auth token. With utils/edit_once.ts, utils/config_paths.ts and the
// keysFile part of generators/init_configs/gen_keys.ts it uses.

import (
	"fmt"
	"github.com/Macioa/imm_stack_install/internal/knowngood"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/injshared"
	"github.com/Macioa/imm_stack_install/internal/names"
)

const mishkaPay = `{:mishka_pay, "~> 0.0.4"}`

// optionalDepsNotInstalled: mishka_pay calls Ash and Oban, which it lists as optional and the
// project does not install. The umbrella's deps.compile alias marks those modules as known-missing,
// so compiling mishka_pay prints no undefined-module warnings.
const optionalDepsNotInstalled = `
  @optional_deps_not_installed [
    Ash.Domain.Info,
    MishkaPay.Ash,
    MishkaPay.Ash.Resource.Info,
    Oban
  ]

  defp no_warn_optional_deps(_args),
    do: Code.put_compiler_option(:no_warn_undefined, @optional_deps_not_installed)
`

const depsCompileAlias = "      \"deps.compile\": [&no_warn_optional_deps/1, \"deps.compile\"],\n"

var aliasesStart = regexp.MustCompile(`(\n  defp aliases do\s*\n\s*\[\s*\n)`)

func withQuietOptionalDeps(content string) string {
	if strings.Contains(content, "no_warn_optional_deps") {
		return content
	}
	return components.ReplaceFirstFunc(aliasesStart, content, func(g []string) string {
		return optionalDepsNotInstalled + g[1] + depsCompileAlias
	})
}

func addPaymentsQuietOptionalDeps(d PaymentsAppData) (string, error) {
	return fsgen.Inject(filepath.Join(d.UmbrellaDir, "mix.exs"), []fsgen.Injection{{Kind: fsgen.Replace, Fn: withQuietOptionalDeps}},
		fsgen.InjectOpts{Caller: "add_payments_quiet_optional_deps"})
}

const depsStart = `(defp deps do\s*\[\s*\n)`

type edit struct {
	marker, anchor string
	replace        func(string) string
}

// editOnce ports edit_once: skipped when marker is there; an error when the JS anchor is missing.
func editOnce(file, marker, anchor string, replace func(string) string, caller string) ([]string, error) {
	return editsOnce(file, caller, edit{marker, anchor, replace})
}

// editsOnce is several edit_once calls on one file, formatted together. Each is its own edit, so a
// rerun adds what an earlier version lacked.
func editsOnce(file, caller string, edits ...edit) ([]string, error) {
	// A file an earlier step edited is formatted now, so these anchors see formatted code
	if err := fsgen.FormatPending([]string{file}); err != nil {
		return nil, err
	}
	changed := []string{}
	for _, e := range edits {
		f, err := editNow(file, e.marker, e.anchor, e.replace, caller)
		if err != nil {
			return nil, err
		}
		if len(f) > 0 {
			changed = f
		}
	}
	return changed, nil
}

func editNow(file, marker, anchor string, replace func(string) string, caller string) ([]string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", caller, err)
	}
	content := string(raw)
	if strings.Contains(content, marker) {
		return nil, nil
	}
	m, _ := fsgen.MustRe(anchor, "").FindStringMatch(content)
	if m == nil {
		return nil, fmt.Errorf("%s: could not find /%s/ in %s", caller, anchor, file)
	}
	start := len(string([]rune(content)[:m.Index]))
	end := start + len(m.String())
	out := content[:start] + replace(m.String()) + content[end:]
	if err := os.WriteFile(file, []byte(out), 0o644); err != nil {
		return nil, err
	}
	fsgen.Track(file, caller)
	return []string{file}, nil
}

// formatted formats edited files now, as the TS format(file) does, so later anchors see formatted code.
func formatted(files []string, err error) ([]string, error) {
	if err != nil || len(files) == 0 {
		return files, err
	}
	// Queued, not formatted now: the next edit of the same file formats it first (editOnce), and
	// the rest go in the command's one format pass. Formatting each now started a mix format VM per step.
	return files, nil
}

// The billing app reads auth's accounts and users, and takes payments with mishka_pay. After a first
// run imm_dep_manager holds mishka_pay in config.exs, so it is added once
func AddPaymentsMixDependency(d PaymentsAppData) ([]string, error) {
	file := filepath.Join(d.BillingDir, "mix.exs")
	authDep := "{" + d.AuthAppAtom + ", in_umbrella: true}"
	auth, err := editOnce(file, authDep, depsStart, func(m string) string { return m + "      " + authDep + ",\n" }, "add_payments_mix_dependency")
	if err != nil {
		return nil, err
	}
	cfg, _ := os.ReadFile(filepath.Join(d.UmbrellaDir, "config", "config.exs"))
	mishka := []string{}
	if !strings.Contains(string(cfg), "{:mishka_pay") {
		if mishka, err = editOnce(file, "{:mishka_pay", depsStart, func(m string) string { return m + "      " + mishkaPay + ",\n" }, "add_payments_mix_dependency"); err != nil {
			return nil, err
		}
	}
	if _, err := addPaymentsQuietOptionalDeps(d); err != nil {
		return nil, err
	}
	if len(mishka) > 0 {
		if err := knowngood.MixDepsGet(d.UmbrellaDir, "add_payments_mix_dependency", false); err != nil {
			return nil, err
		}
	}
	files := append(auth, mishka...)
	if len(auth) > 0 && len(mishka) > 0 {
		files = auth
	}
	return formatted(files, nil)
}

// mishka_installer's registry, the keys plugin, the webhook listener and member billing, before the endpoint
func AddPaymentsApplication(d PaymentsAppData) ([]string, error) {
	w := d.Web
	return formatted(editsOnce(filepath.Join(d.BillingDir, "lib", d.BillingApp, "application.ex"), "add_payments_application",
		edit{"MishkaPay.Registry", `(\n\s*)(` + w + `\.Endpoint\n)`, func(m string) string {
			return strings.Replace(m, w+".Endpoint", "MishkaPay.Registry,\n        "+w+".Payments.Keys,\n        "+w+".Payments.WebhookListener,\n        "+w+".Endpoint", 1)
		}},
		edit{w + ".Payments.MemberBilling", w + `\.Payments\.WebhookListener,\n`, func(m string) string {
			return m + "        " + w + ".Payments.MemberBilling,\n"
		}}))
}

func AddPaymentsEndpoint(d PaymentsAppData) ([]string, error) {
	return formatted(editOnce(filepath.Join(d.BillingDir, "lib", d.BillingApp, "endpoint.ex"), "MishkaPay.Webhook",
		`(\n\s*)(plug\(?Plug\.Parsers)`,
		func(m string) string {
			p := fsgen.MustRe(`plug\(?Plug\.Parsers`, "")
			hit, _ := p.FindStringMatch(m)
			s := hit.String()
			return strings.Replace(m, s, "plug(MishkaPay.Webhook, at: \"/pay/webhooks\")\n\n  "+s, 1)
		}, "add_payments_endpoint"))
}

func signedInPaymentRoutes(web string) string {
	return `
  pipeline :payments_api do
    plug(:accepts, ["json"])
    plug(` + AuthAPI.ApiNameCamel + `.Plugs.ApiAuth)
  end

  scope "/api/payments", ` + web + ` do
    pipe_through(:payments_api)

    get("/providers", PaymentsJSONController, :providers)
    get("/plans", PaymentsJSONController, :plans)
    post("/plans", PaymentsJSONController, :create_plan)
    get("/entitlements", PaymentsJSONController, :entitlements)
    post("/checkout", PaymentsJSONController, :checkout)
    get("/", PaymentsJSONController, :index)
    get("/:id", PaymentsJSONController, :show)
  end
`
}

const planChangeRoutes = `
    delete("/plans/:id", PaymentsJSONController, :retire_plan)
    get("/subscription", PaymentsJSONController, :subscription)
    get("/disabled_accounts", PaymentsJSONController, :disabled_accounts)
    put("/subscription", PaymentsJSONController, :switch_plan)
    delete("/subscription", PaymentsJSONController, :cancel)
    post("/subscription/preview", PaymentsJSONController, :preview_switch)
    post("/subscription/resume", PaymentsJSONController, :resume)`

// AddPaymentsRouter: plan changes go above "/:id", which would answer them, also in a router made
// before they existed.
func AddPaymentsRouter(d PaymentsAppData) ([]string, error) {
	return formatted(editsOnce(filepath.Join(d.BillingDir, "lib", d.BillingApp, "router.ex"), "add_payments_router",
		edit{"PaymentsJSONController", `(\n\s*if Application\.compile_env\(:\w+, :dev_routes\) do)`,
			func(m string) string { return signedInPaymentRoutes(d.Web) + m }},
		edit{":switch_plan", `\n\s*get\(?\s*"\/", PaymentsJSONController, :index\)?`,
			func(m string) string { return planChangeRoutes + m }}))
}

const rootConfig = `
# Payments (immutable -add_payments): mishka_pay's providers
config :mishka_pay, providers: [MishkaPay.Providers.Stripe, MishkaPay.Providers.PayPal]

# mishka_pay's money library: exchange rates are not used
config :ex_money, auto_start_exchange_rate_service: false

config :mishka_installer, MishkaInstaller.MnesiaRepo,
  essential: [MishkaInstaller.Event.Event, MishkaInstaller.Installer.Installer]
`

func memberLimitConfig(d PaymentsAppData) string {
	return "\n# Accounts take no more members than their plan allows: the auth app asks the billing app\nconfig " +
		d.AuthAppAtom + ", :member_limit, {" + d.Web + ".Payments.Limits, :allow_member}\n"
}

const envConfigImport = `(\n# Import environment specific config)|(\nimport_config "#\{config_env\(\)\}\/config.exs")`

func AddPaymentsConfig(d PaymentsAppData) ([]string, error) {
	return formatted(editsOnce(filepath.Join(d.UmbrellaDir, "config", "config.exs"), "add_payments_config",
		edit{"config :mishka_pay", envConfigImport, func(m string) string { return rootConfig + m }},
		edit{":member_limit", envConfigImport, func(m string) string { return memberLimitConfig(d) + m }}))
}

// runtimeMnesia: mishka_installer's Mnesia folder, one per node name. Mnesia ties its files to the
// node that made them, so a named node or a release never opens another node's files.
const runtimeMnesia = `
mnesia_dir_for_this_node = Path.expand("../.mnesia/#{config_env()}/#{node()}", __DIR__)
config :mishka_installer, MishkaInstaller.MnesiaRepo, mnesia_dir: mnesia_dir_for_this_node
`

func AddPaymentsRuntimeConfig(d PaymentsAppData) ([]string, error) {
	return formatted(editOnce(filepath.Join(d.UmbrellaDir, "config", "runtime.exs"), "MishkaInstaller.MnesiaRepo",
		`(import Config\n)`,
		func(m string) string { return m + runtimeMnesia }, "add_payments_runtime_config"))
}

// --- utils/config_paths.ts ---

var configEnvs = []string{"dev", "test", "prod", "docker"}

func envConfigFile(umbrella, env string) string {
	return filepath.Join(umbrella, "config", env, "config.exs")
}
func envKeysDir(umbrella, env string) string {
	return filepath.Join(umbrella, "config", env, "external_service_keys")
}
func envKeyFile(umbrella, env, category string) string {
	return filepath.Join(envKeysDir(umbrella, env), category+".exs")
}

// Tests charge nothing: the Fake gateway, and mishka_pay's HTTP client stubbed if anything reaches
// it. Member billing would use the database outside a test's sandbox, so it is off. Auth's tests run
// without the billing database, so there is no member limit.
func AddPaymentsTestConfig(d PaymentsAppData) ([]string, error) {
	return formatted(editsOnce(envConfigFile(d.UmbrellaDir, "test"), "add_payments_test_config",
		edit{":payments_gateway", `(import Config\n)`, func(m string) string {
			return m + "\n# Payments run on the Fake gateway in tests: no keys, no network\nconfig :" + d.BillingApp + ", :payments_gateway, " + d.Web +
				".Payments.Gateway.Fake\nconfig :mishka_pay, req_options: [plug: {Req.Test, MishkaPay.Client}]\n"
		}},
		edit{":member_billing", `\nconfig :\w+, :payments_gateway, .*\n`,
			func(m string) string { return m + "config :" + d.BillingApp + ", :member_billing, false\n" }},
		edit{":member_limit", `\nconfig :\w+, :member_billing, .*\n`,
			func(m string) string { return m + "config " + d.AuthAppAtom + ", :member_limit, nil\n" }}))
}

// --- generators/init_configs/gen_keys.ts (keysFile) ---

type keyGroup struct {
	group   string
	comment []string
	keys    [][2]string
}

var paymentGroups = []keyGroup{
	{"stripe", []string{
		"Stripe: https://dashboard.stripe.com/apikeys (sk_test_ keys in every environment but prod)",
		"Webhook endpoint: <billing host>/pay/webhooks/stripe/<master account id>; its signing secret is webhook_secret",
	}, [][2]string{{"secret_key", ""}, {"publishable_key", ""}, {"webhook_secret", ""}}},
	{"paypal", []string{
		"PayPal: https://developer.paypal.com/dashboard/applications (sandbox app outside prod)",
		`Webhook: <billing host>/pay/webhooks/paypal/<master account id>; webhook_id is its WH- id; live: "true" for live mode`,
	}, [][2]string{{"client_id", ""}, {"secret", ""}, {"webhook_id", ""}, {"live", ""}}},
}

func keysHeader(appName, env, title string) string {
	return "import Config\n\n# " + title + " keys for the " + env + ` environment.
#
# Read by ` + names.ToUpperCamel(appName) + `.Settings when the app starts, and named <GROUP>_<KEY> (email: [api_key: ""] is
# EMAIL_API_KEY). A value here wins over the env var of that name, which wins over Infisical; a blank
# one leaves it to them. With APP_ENV=prod this file is ignored: set the value in Infisical, or push
# it there with MIX_ENV=prod mix infisical.add_local_keys. Never commit real secrets.
# A feature whose keys are missing everywhere is switched off.
`
}

func groupBlock(g keyGroup) string {
	lines := []string{}
	for _, c := range g.comment {
		lines = append(lines, strings.TrimRight("    # "+c, " \t"))
	}
	keys := []string{}
	for _, k := range g.keys {
		keys = append(keys, "      "+k[0]+": "+fmt.Sprintf("%q", k[1]))
	}
	lines = append(lines, "    "+g.group+": [", strings.Join(keys, ",\n"), "    ]")
	return strings.Join(lines, "\n")
}

func keysFile(appName, env, category, title string, groups []keyGroup) string {
	blocks := []string{}
	for _, g := range groups {
		blocks = append(blocks, groupBlock(g))
	}
	return keysHeader(appName, env, title) + "\nconfig :" + appName + ", :keys,\n  " + category + ": [\n" + strings.Join(blocks, ",\n\n") + "\n  ]\n"
}

// Never overwrite a keys file: it may already hold pasted secrets
func addPaymentsEnvKeys(d PaymentsAppData, env string) ([]string, error) {
	file := envKeyFile(d.UmbrellaDir, env, "payments")
	if _, err := os.Stat(file); err == nil {
		return []string{file}, nil
	}
	return one(fsgen.Generate(envKeysDir(d.UmbrellaDir, env), "payments.exs", keysFile(d.AppNameSnake, env, "payments", "Payments", paymentGroups), "add_payments_keys"))
}

const runtimeMarker = "# Payments (external_service_keys/payments.exs)"

// paymentGroupsList: Elixir's [stripe: [:secret_key, ...], ...], the settings the gateway reads.
func paymentGroupsList() string {
	groups := []string{}
	for _, g := range paymentGroups {
		keys := []string{}
		for _, k := range g.keys {
			keys = append(keys, ":"+k[0])
		}
		groups = append(groups, g.group+": ["+strings.Join(keys, ", ")+"]")
	}
	return strings.Join(groups, ", ")
}

func runtimePayments(d PaymentsAppData) string {
	return "\n" + runtimeMarker + ": a provider takes payments once its secret resolves\nconfig :" + d.BillingApp + ", payments: " +
		d.AppNameCamel + ".Settings.groups(" + paymentGroupsList() + ")\n"
}

func addPaymentsRuntimeKeys(d PaymentsAppData) ([]string, error) {
	files, err := injshared.InjectAfterSettings(d.AppData, injshared.Block{Marker: runtimeMarker, Block: runtimePayments(d)}, "add_payments_runtime_keys")
	for _, f := range files {
		fsgen.Track(f, "add_payments_runtime_keys")
	}
	return formatted(files, err)
}

func AddPaymentsKeys(d PaymentsAppData) ([]string, error) {
	out := []string{}
	for _, env := range configEnvs {
		f, err := addPaymentsEnvKeys(d, env)
		if err != nil {
			return out, err
		}
		out = append(out, f...)
	}
	rt, err := addPaymentsRuntimeKeys(d)
	return append(out, rt...), err
}

// The example data loads with the billing database's seeds
func AddPaymentsSeeds(d PaymentsAppData) ([]string, error) {
	if _, err := os.Stat(d.SeedsFile); err != nil {
		return nil, nil
	}
	return editOnce(d.SeedsFile, "Payments.Seeds", `\s*$`, func(string) string {
		return "\n\n# Example billing at $0.50: plans, a demo account tree, subscriptions, purchases and payments (immutable -add_payments)\nif Code.ensure_loaded?(" +
			d.Web + ".Payments.Seeds), do: " + d.Web + ".Payments.Seeds.run()\n"
	}, "add_payments_seeds")
}

// mishka_installer keeps its plugin registry in .mnesia/<env>
func AddPaymentsGitignore(d PaymentsAppData) ([]string, error) {
	file := filepath.Join(d.UmbrellaDir, ".gitignore")
	if _, err := os.Stat(file); err != nil {
		return nil, nil
	}
	return editOnce(file, ".mnesia", `[\s\S]*`, func(c string) string {
		return strings.TrimRight(c, " \t\r\n") + "\n\n# mishka_installer's plugin registry (immutable -add_payments)\n/.mnesia/\n"
	}, "add_payments_gitignore")
}
