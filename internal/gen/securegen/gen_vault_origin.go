package securegen

// Ports generators/secure_gen/gen_vault_origin.ts.

import (
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

func vaultAppDir(g Generator) string {
	return filepath.Join(g.App.AppDir, g.App.AppNameSnake+"_vault")
}

// packageJSON is JSON.stringify(package, null, 2) + "\n".
func packageJSON(g Generator) string {
	return `{
  "name": "` + g.App.AppNameSnake + `_vault",
  "private": true,
  "version": "0.0.0",
  "type": "module",
  "description": "The vault origin: the iframe that holds secret values, served from its own subdomain",
  "scripts": {
    "dev": "node server.mjs",
    "start": "node server.mjs",
    "build": "node server.mjs --build"
  }
}
`
}

// GenVaultOrigin writes the vault origin app once: its page, widget, server, package.json and README.
func GenVaultOrigin(g Generator) error {
	dir, caller, v := vaultAppDir(g), "gen_vault_origin", appVars(g.App)
	public := filepath.Join(dir, "public")
	once := func(d, name, content string) func() error {
		return func() error { _, err := fsgen.GenerateOnce(d, name, content, caller); return err }
	}
	return sequence([]func() error{
		once(public, "index.html", render("index_html", tmpl.Vars{})),
		once(public, "vault-widget.js", render("vault_widget_js", tmpl.Vars{})),
		once(dir, "server.mjs", render("server_mjs", v)),
		once(dir, "package.json", packageJSON(g)),
		once(dir, "README.md", render("readme", v)),
	})
}
