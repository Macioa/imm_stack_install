package securegen

// Ports injectors/secure_gen/inject_vault.ts, with injectors/shared/app_children.ts (with_child)
// and append_once (injectors/index.ts).

import (
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/dlclark/regexp2"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/injshared"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

const vaultDevOrigin = "http://localhost:4100"

const vaultMarker = "# ** VAULT **"

var (
	apiScope          = fsgen.MustRe(injshared.ApiScope, injshared.ApiScopeFlags)
	apiPipeline       = fsgen.MustRe(`^  pipeline :api do`, "m")
	childrenListStart = fsgen.MustRe(`children =\s*(?:ImmQueue\.children\(\s*)?\[\s*\n`, "")
)

// key is 32 random bytes in url-safe base64 without padding.
func key() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func kindPath(g Generator) string { return "/" + g.Name.SingleSnake + "_vault" }

// replaceFirst replaces re's first match in content through fn, as String.replace without g.
func replaceFirst(re *regexp2.Regexp, content string, fn func(match string) string) string {
	m, _ := re.FindStringMatch(content)
	if m == nil {
		return content
	}
	start := len(string([]rune(content)[:m.Index]))
	end := start + len(m.String())
	return content[:start] + fn(m.String()) + content[end:]
}

func afterAPIScope(marker, routes string) fsgen.Injection {
	return fsgen.Injection{Kind: fsgen.Replace, Fn: func(content string) string {
		if strings.Contains(content, marker) {
			return content
		}
		return replaceFirst(apiScope, content, func(m string) string { return m + routes })
	}}
}

type fileInjection struct {
	file      string
	injection fsgen.Injection
}

func kindRoutesInjection(g Generator) fileInjection {
	c, path := g.Generate.HttpController, kindPath(g)
	routes := "\nget \"" + path + "\", " + c + ", :index" +
		"\npost \"" + path + "\", " + c + ", :create" +
		"\ndelete \"" + path + "/:id\", " + c + ", :delete" +
		"\npost \"" + path + "/:id/vault_token\", " + c + ", :mint_token"
	return fileInjection{
		filepath.Join(g.Target.WebDir, "lib", g.Target.WebLib, "router.ex"),
		afterAPIScope(`"`+path+`", `+c, routes),
	}
}

func vaultScopeInjection(g Generator) fileInjection {
	scope := render("vault_scope", tmpl.Vars{"webModule(generator)": webModule(g)})
	return fileInjection{filepath.Join(webLibDir(g), "router.ex"), fsgen.Injection{Kind: fsgen.Replace, Fn: func(content string) string {
		if strings.Contains(content, "VaultIoController") {
			return content
		}
		return replaceFirst(apiPipeline, content, func(m string) string { return scope + "  pipeline :api do" })
	}}}
}

func stepUpInjection(g Generator) fileInjection {
	routes := "\nget \"/vault/step_up\", VaultStepUpController, :status" +
		"\npost \"/vault/step_up/password\", VaultStepUpController, :password" +
		"\npost \"/vault/step_up/challenge\", VaultStepUpController, :challenge" +
		"\npost \"/vault/step_up/passkey\", VaultStepUpController, :passkey"
	return fileInjection{filepath.Join(webLibDir(g), "router.ex"), afterAPIScope("VaultStepUpController", routes)}
}

// injectRouters applies the router edits in order, one write per router file.
func injectRouters(g Generator) error {
	order, byFile := []string{}, map[string][]fsgen.Injection{}
	for _, fi := range []fileInjection{kindRoutesInjection(g), vaultScopeInjection(g), stepUpInjection(g)} {
		if _, ok := byFile[fi.file]; !ok {
			order = append(order, fi.file)
		}
		byFile[fi.file] = append(byFile[fi.file], fi.injection)
	}
	for _, file := range order {
		if _, err := fsgen.Inject(file, byFile[file], fsgen.InjectOpts{Caller: "inject_vault_routers"}); err != nil {
			return err
		}
	}
	return nil
}

// withChild ports with_child: adds a child to application.ex's children list, once.
func withChild(child string) func(string) string {
	return func(content string) string {
		found, _ := childrenListStart.MatchString(content)
		if strings.Contains(content, child) {
			return content
		}
		if !found {
			logx.Log(1, "RED", "\nCould not find the children list in application.ex: add "+child+" to it by hand.\n")
			return content
		}
		return replaceFirst(childrenListStart, content, func(m string) string { return m + "      " + child + ",\n" })
	}
}

func injectTokenStore(g Generator) error {
	a := g.App
	file := filepath.Join(a.LibDir, "lib", a.AppNameSnake, "application.ex")
	_, err := fsgen.Inject(file, []fsgen.Injection{{Kind: fsgen.Replace, Fn: withChild(a.AppNameCamel + ".Vault.TokenStore.Keeper")}},
		fsgen.InjectOpts{Caller: "inject_vault_token_store"})
	return err
}

func devKeys(a appdata.AppData) string {
	return render("dev_keys", tmpl.Merge(appVars(a), tmpl.Vars{"key1": key(), "key2": key(), "VAULT_DEV_ORIGIN": vaultDevOrigin}))
}

// appendOnce ports append_once for an existing file: the block after the trimmed content, once per marker.
func appendOnce(file, text, caller string) error {
	if _, err := os.Stat(file); err != nil {
		return nil
	}
	_, err := fsgen.InjectOnce(file, vaultMarker, []fsgen.Injection{{Kind: fsgen.Replace, Fn: func(content string) string {
		return strings.TrimRightFunc(content, unicode.IsSpace) + "\n" + text
	}}}, fsgen.InjectOpts{Caller: caller})
	return err
}

func injectVaultConfig(g Generator) error {
	a, caller := g.App, "inject_vault_config"
	config := filepath.Join(a.UmbrellaDir, "config")
	return sequence([]func() error{
		func() error { return appendOnce(filepath.Join(config, "dev", "config.exs"), devKeys(a), caller) },
		func() error { return appendOnce(filepath.Join(config, "test", "config.exs"), devKeys(a), caller) },
		func() error {
			return appendOnce(filepath.Join(config, "runtime.exs"), render("runtime_vault", appVars(a)), caller)
		},
	})
}

// InjectVault wires the vault into the routers, the core supervision tree and the configs.
func InjectVault(g Generator) error {
	return sequence([]func() error{
		func() error { return injectRouters(g) },
		func() error { return injectTokenStore(g) },
		func() error { return injectVaultConfig(g) },
	})
}
