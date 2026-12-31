// Package payments ports generators/add_payments, injectors/add_payments and composite/add_payments.
package payments

import (
	"embed"
	"path/filepath"
	"strconv"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

//go:embed templates/*.tmpl
var templates embed.FS

// PaymentsAppData mirrors the TS PaymentsAppData (generators/add_payments/payments_app_data.ts).
type PaymentsAppData struct {
	api.ApiAppData
	BillingApp     string
	Web            string
	Repo           string
	AuthWeb        string
	AuthRepo       string
	BillingDir     string
	DbDir          string
	PaymentsDir    string
	ControllersDir string
	TestDir        string
	MigrationsDir  string
	SeedsFile      string
}

// AuthAPI and BillingAPI mirror AUTH_API and BILLING_API.
var (
	AuthAPI    = api.ApiAppData{ApiNameSnake: "auth", ApiNameCamel: "AuthWeb"}
	BillingAPI = api.ApiAppData{ApiNameSnake: "billing", ApiNameCamel: "BillingWeb"}
)

// ApiData ports apiData: the app as the named API, with its dev port resolved.
func ApiData(app appdata.AppData, a api.ApiAppData) api.ApiAppData {
	a.AppData = app
	return api.ResolvePort(a)
}

// Data ports paymentsAppData.
func Data(a api.ApiAppData) PaymentsAppData {
	billingApp := a.AppNameSnake + "_billing"
	billingDir := filepath.Join(a.AppDir, billingApp)
	dbDir := filepath.Join(a.AppDir, a.AppNameSnake+"_billing_db")
	a.ApiNameSnake, a.ApiNameCamel = BillingAPI.ApiNameSnake, BillingAPI.ApiNameCamel
	return PaymentsAppData{
		ApiAppData:     a,
		BillingApp:     billingApp,
		Web:            BillingAPI.ApiNameCamel,
		Repo:           a.AppNameCamel + ".BillingRepo",
		AuthWeb:        AuthAPI.ApiNameCamel,
		AuthRepo:       a.AuthRepo,
		BillingDir:     billingDir,
		DbDir:          dbDir,
		PaymentsDir:    filepath.Join(billingDir, "lib", billingApp, "payments"),
		ControllersDir: filepath.Join(billingDir, "lib", billingApp, "controllers"),
		TestDir:        filepath.Join(billingDir, "test", "payments"),
		MigrationsDir:  filepath.Join(dbDir, "priv", "billing_repo", "migrations"),
		SeedsFile:      filepath.Join(dbDir, "priv", "billing_repo", "seeds.exs"),
	}
}

func render(name string, vars tmpl.Vars) string {
	raw, err := templates.ReadFile("templates/" + name + ".tmpl")
	if err != nil {
		panic(err)
	}
	return tmpl.Must(string(raw), vars)
}

func vars(d PaymentsAppData) tmpl.Vars {
	return tmpl.Merge(tmpl.FromApp(d.AppData), tmpl.Vars{
		"Web":         d.Web,
		"Repo":        d.Repo,
		"AuthWeb":     d.AuthWeb,
		"AuthRepo":    d.AuthRepo,
		"BillingApp":  d.BillingApp,
		"AuthAppAtom": d.AuthAppAtom,
		"ApiPort":     apiPort(d.ApiPort),
	})
}

// ${ApiPort || 4004}
func apiPort(p int) string {
	if p == 0 {
		return "4004"
	}
	return strconv.Itoa(p)
}

type genFile struct{ dir, name, content string }

func one(f string, err error) ([]string, error) {
	if err != nil {
		return nil, err
	}
	return []string{f}, nil
}
