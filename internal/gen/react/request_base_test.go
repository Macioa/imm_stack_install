package react

import "testing"

func TestApiRequestBase(t *testing.T) {
	imports, constants, base := apiRequestBase("web", "./index", []string{"dispatchSingle", "pageOf"})
	if imports != `import { Request, dispatchSingle, pageOf } from "./index";` || constants != "" || base != "" {
		t.Fatalf("web: %q %q %q", imports, constants, base)
	}
	imports, constants, base = apiRequestBase("billing", "./index", []string{"dispatchSingle", "pageOf"})
	if imports != `import { Request, dispatchSingle, pageOf, withSlash } from "./index";` || base != "baseUrl, " ||
		constants != "\nconst apiUrl = (import.meta as any).env[\"VITE_UI_BILLING_URL\"];\nconst baseUrl = apiUrl ? `${withSlash(apiUrl)}api/` : undefined;\n" {
		t.Fatalf("billing: %q %q %q", imports, constants, base)
	}
}
