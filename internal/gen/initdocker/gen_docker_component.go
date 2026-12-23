package initdocker

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/init_docker/gen_docker_component.ts.

func componentHeader(c Component, from string) string {
	return render("header", tmpl.Vars{"SYNTAX": Syntax, "name": c.Name, "app": c.App, "from": from})
}

func releaseStage(c Component) string {
	return "FROM elixir_build AS " + c.Name + "_release\nRUN mix release.component " + c.Name + " /release"
}

func signingEnv(c Component, key string) string {
	return strings.ToUpper(c.Name) + "_ANDROID_" + key
}

var signingSecrets = [][2]string{
	{"keystore", "KEYSTORE_BASE64"},
	{"keystore_password", "KEYSTORE_PASSWORD"},
	{"key_alias", "KEY_ALIAS"},
	{"key_password", "KEY_PASSWORD"},
}

func secretFlagPerLine(c Component) string {
	parts := []string{}
	for _, s := range signingSecrets {
		parts = append(parts, "--secret id="+s[0]+",env="+signingEnv(c, s[1]))
	}
	return strings.Join(parts, " \\\n#     ")
}

func secretMounts() string {
	parts := []string{}
	for _, s := range signingSecrets {
		parts = append(parts, "    --mount=type=secret,id="+s[0])
	}
	return strings.Join(parts, " \\\n")
}

// expose: `${component.port ? `EXPOSE ${containerPort(component)}\n` : ""}`
func expose(c Component) string {
	if c.Port == 0 {
		return ""
	}
	return "EXPOSE " + strconv.Itoa(containerPort(c)) + "\n"
}

// ComponentDockerfile ports componentDockerfile.
func ComponentDockerfile(c Component) string {
	switch c.Kind {
	case "db":
		stage := PgStage(c.Aspects)
		return render("db_component", tmpl.Vars{"header": componentHeader(c, stage), "stage": stage, "name": c.Name, "app": c.App})
	case "ui":
		return render("ui_component", tmpl.Vars{"header": componentHeader(c, "elixir_build, node_runtime"), "release": releaseStage(c), "name": c.Name})
	case "mobile":
		return render("mobile_component", tmpl.Vars{"SYNTAX": Syntax, "name": c.Name, "app": c.App, "secretFlags": secretFlagPerLine(c), "secretMounts": secretMounts()})
	default:
		return render("elixir_component", tmpl.Vars{"header": componentHeader(c, "elixir_build, elixir_runtime"), "release": releaseStage(c), "name": c.Name, "expose": expose(c)})
	}
}

// GenDockerComponent ports gen_docker_component: written once, later runs keep the user's changes.
func GenDockerComponent(a appdata.AppData, c Component) ([]string, error) {
	file := ComponentFile(c)
	if _, err := os.Stat(filepath.Join(a.ComponentsDir, file)); err == nil {
		return nil, nil
	}
	f, err := fsgen.Generate(a.ComponentsDir, file, ComponentDockerfile(c), "gen_docker_component")
	return []string{f}, err
}
