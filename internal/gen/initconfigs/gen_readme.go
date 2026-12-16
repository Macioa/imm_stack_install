// Package initconfigs ports sync_readme from generators/init_configs/gen_readme.ts: the umbrella
// README's Structure and Repositories block, rewritten for the apps the project has now. Init
// writes the README itself (cached output), so only sync_readme is ported.
package initconfigs

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/settings"
)

const (
	start = "<!-- immutable:apps -->"
	end   = "<!-- /immutable:apps -->"
)

var (
	domainRe = regexp.MustCompile(`^(https?://)?[\w-]+(\.[\w-]+)+/`)
	schemeRe = regexp.MustCompile(`^https?://`)
)

// describe: what an app is, from its component kind and the suffix of its name
func describe(c components.Component) string {
	switch c.Kind {
	case "db":
		return "Database (Ecto repo and migrations)"
	case "ui":
		return "React/TypeScript frontend"
	case "mobile":
		return "Expo mobile app"
	}
	switch {
	case strings.HasSuffix(c.Name, "_queue"):
		return "Queue"
	case strings.HasSuffix(c.Name, "_worker"):
		return "Worker"
	case c.Name == "auth":
		return "Auth API (accounts, sessions, OAuth)"
	}
	return "Phoenix API"
}

// repoName: the lib is <app>_lib, every other app is named after its folder (utils/git)
func repoName(app string, a appdata.AppData) string {
	if app == a.AppNameSnake {
		return a.AppNameSnake + "_lib"
	}
	return app
}

// repoURL: gitDom is "github.com/my_org" or a full URL; unset, an app has no repository link
func repoURL(gitDom, repo string) string {
	if !domainRe.MatchString(gitDom) {
		return ""
	}
	scheme := "https://"
	if schemeRe.MatchString(gitDom) {
		scheme = ""
	}
	return scheme + strings.TrimSuffix(gitDom, "/") + "/" + repo
}

func appsBlock(a appdata.AppData) string {
	gitDom := settings.Get("gitDom")
	apps := [][2]string{{a.AppNameSnake, "Domain Lib (Elixir + TS)"}}
	for _, c := range components.GetComponents(a) {
		apps = append(apps, [2]string{c.App, describe(c)})
	}
	lines := []string{}
	for _, app := range apps {
		repo := repoName(app[0], a)
		link := "`" + repo + "`"
		if url := repoURL(gitDom, repo); url != "" {
			link = "[" + repo + "](" + url + ")"
		}
		lines = append(lines, "| `apps/"+app[0]+"/` | "+app[1]+" | "+link+" |")
	}
	umbrella := repoURL(gitDom, a.AppNameSnake+"_umbrella")
	umbrellaLink, hint := "`"+a.AppNameSnake+"_umbrella`", "\nSet a git domain (`immutable -settings gitDom: github.com/my_org`) to link them."
	if umbrella != "" {
		umbrellaLink, hint = "["+a.AppNameSnake+"_umbrella]("+umbrella+")", ""
	}
	return start + "\n## Structure\n\n| App | What it is | Repository |\n|---|---|---|\n" + strings.Join(lines, "\n") +
		"\n\n## Repositories\n\nThe umbrella holds each app as its own repository: " + umbrellaLink + "." + hint + "\n" + end
}

// SyncReadme ports sync_readme: rewrites the Structure and Repositories block for the apps the
// project has now. Returns "" when the README has no such block.
func SyncReadme(a appdata.AppData) (string, error) {
	file := filepath.Join(a.UmbrellaDir, "README.md")
	raw, _ := os.ReadFile(file)
	readme := string(raw)
	s, e := strings.Index(readme, start), strings.Index(readme, end)
	if s < 0 || e < 0 {
		return "", nil
	}
	return file, os.WriteFile(file, []byte(readme[:s]+appsBlock(a)+readme[e+len(end):]), 0o644)
}
