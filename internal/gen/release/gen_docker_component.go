package release

import (
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

const mailpitVersion = "1.34.0" // generators/add_auth/add_auth_mailpit.ts MAILPIT_VERSION

func sharedVars() tmpl.Vars {
	return tmpl.Merge(images, tmpl.Vars{"SYNTAX": Syntax, "CONTAINER_PORT": port, "MAILPIT_VERSION": mailpitVersion})
}

type sharedFile struct{ file, tmpl string }

var mobileShared = sharedFile{"mobile.dockerfile", "mobile_shared"}

var shared = []sharedFile{
	{"elixir.dockerfile", "elixir_shared"},
	{"node.dockerfile", "node_shared"},
	{"postgres.dockerfile", "postgres_shared"},
	{"mailpit.dockerfile", "mailpit_shared"},
}

func sharedContent(f sharedFile) string { return render(f.tmpl, sharedVars()) }

// GenDockerShared ports gen_docker_shared: the shared stages, rewritten.
func GenDockerShared(a appdata.AppData) ([]string, error) {
	out := []string{}
	for _, f := range shared {
		files, err := generate(a.SharedDir, f.file, sharedContent(f), "gen_docker_shared")
		if err != nil {
			return nil, err
		}
		out = append(out, files...)
	}
	return out, nil
}

// GenDockerSharedMobile ports gen_docker_shared_mobile: once, a project's copy may hold changes.
func GenDockerSharedMobile(a appdata.AppData) ([]string, error) {
	return generateOnce(a.SharedDir, mobileShared.file, sharedContent(mobileShared), "gen_docker_shared_mobile")
}

func componentVars(c Component, from string) tmpl.Vars {
	v := tmpl.Vars{
		"SYNTAX": Syntax, "name": c.Name, "app": c.App, "from": from,
		"component.name": c.Name, "component.app": c.App, "pgStage": PgStage(c.Aspects),
	}
	v["header"] = render("component_header", v)
	v["expose"] = expose(c)
	v["releaseStage"] = render("release_stage", v)
	return v
}

// SigningEnv: Android signing keys, named in config/<env>/external_service_keys/mobile.exs
func SigningEnv(c Component, key string) string {
	return names.ToCAPS(c.Name) + "_ANDROID_" + key
}

var SigningSecrets = [][2]string{
	{"keystore", "KEYSTORE_BASE64"},
	{"keystore_password", "KEYSTORE_PASSWORD"},
	{"key_alias", "KEY_ALIAS"},
	{"key_password", "KEY_PASSWORD"},
}

func secretFlagPerLine(c Component) string {
	parts := []string{}
	for _, s := range SigningSecrets {
		parts = append(parts, "--secret id="+s[0]+",env="+SigningEnv(c, s[1]))
	}
	return strings.Join(parts, " \\\n#     ")
}

func secretMounts() string {
	parts := []string{}
	for _, s := range SigningSecrets {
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
		return render("db_component", componentVars(c, PgStage(c.Aspects)))
	case "ui":
		return render("ui_component", componentVars(c, "elixir_build, node_runtime"))
	case "mobile":
		return render("mobile_component", tmpl.Merge(componentVars(c, ""), tmpl.Vars{"secretFlags": secretFlagPerLine(c), "secretMounts": secretMounts()}))
	default:
		return render("elixir_component", componentVars(c, "elixir_build, elixir_runtime"))
	}
}

// GenDockerComponent ports gen_docker_component: written once, later runs keep the user's changes.
func GenDockerComponent(a appdata.AppData, c Component) ([]string, error) {
	return generateOnce(a.ComponentsDir, ComponentFile(c), ComponentDockerfile(c), "gen_docker_component")
}
