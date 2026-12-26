package release

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/gen_release_dockerfile.ts, gen_release_terraform.ts and
// composite/release/release.ts.

type Release struct {
	Env        string
	Components []Component
	// IsPublic: anyone may call its APIs once deployed (-public)
	IsPublic bool
}

// ReleaseName: prod__web-auth-auth_db, the env and its components
func ReleaseName(r Release) string {
	parts := []string{}
	for _, c := range r.Components {
		parts = append(parts, c.Name)
	}
	return r.Env + "__" + strings.Join(parts, "-")
}

func ReleaseDir(a appdata.AppData, r Release) string { return filepath.Join(a.BuildDir, r.Env) }

// TerraformName: prod__web-auth-auth_db__gcp: named by cloud, so clouds never share Terraform state
func TerraformName(r Release, cloud string) string { return ReleaseName(r) + "__" + cloud }

func TerraformDir(a appdata.AppData, r Release, cloud string) string {
	return filepath.Join(ReleaseDir(a, r), TerraformName(r, cloud))
}

// projectCopyOr: the project's own copy when there is one, so changes made to it are released
func projectCopyOr(file string, fallback func() string) string {
	if raw, err := os.ReadFile(file); err == nil {
		return string(raw)
	}
	return fallback()
}

func withoutSyntax(dockerfile string) string {
	return strings.TrimSpace(strings.Replace(dockerfile, Syntax+"\n", "", 1))
}

// sharedFilesBuiltFrom: shared files whose stages these components build FROM (Mailpit is dev only)
func sharedFilesBuiltFrom(cs []Component) []sharedFile {
	stages := []string{}
	for _, c := range cs {
		stages = append(stages, BaseStages(c)...)
	}
	any := func(test func(string) bool) bool {
		for _, s := range stages {
			if test(s) {
				return true
			}
		}
		return false
	}
	needs := map[string]bool{
		"elixir.dockerfile":   any(func(s string) bool { return strings.HasPrefix(s, "elixir") }),
		"node.dockerfile":     has(stages, "node_runtime"),
		"postgres.dockerfile": any(func(s string) bool { return strings.HasPrefix(s, "pg") }),
		"mobile.dockerfile":   has(stages, "mobile_deps"),
	}
	out := []sharedFile{}
	for _, f := range append(append([]sharedFile{}, shared...), mobileShared) {
		if needs[f.file] {
			out = append(out, f)
		}
	}
	return out
}

var runtimeStage = regexp.MustCompile(`(?m)^FROM elixir_runtime AS \w+$`)

// withAppEnv: each image is built for one env, so a container of it starts under that env's rules
func withAppEnv(env, dockerfile string) string {
	m := runtimeStage.FindStringIndex(dockerfile)
	if m == nil {
		return dockerfile
	}
	return dockerfile[:m[1]] + "\nENV APP_ENV=" + env + dockerfile[m[1]:]
}

func runtimeSettings(env string) string {
	if env == "prod" {
		return "run them with INFISICAL_PROJECT_ID, INFISICAL_ENV,\n# INFISICAL_CLIENT_ID and INFISICAL_CLIENT_SECRET, and every setting is read from Infisical as they start."
	}
	return "settings come from Infisical (INFISICAL_* env vars) and env\n# vars as they start, env vars winning."
}

// selfContainedDockerfile: the shared stages once, taken from the project's own copy when there is
// one, then a target per component
func selfContainedDockerfile(a appdata.AppData, r Release) string {
	parts, targets := []string{}, []string{}
	add := func(dockerfile string) { parts = append(parts, withAppEnv(r.Env, withoutSyntax(dockerfile))) }
	for _, f := range sharedFilesBuiltFrom(r.Components) {
		add(projectCopyOr(filepath.Join(a.SharedDir, f.file), func() string { return sharedContent(f) }))
	}
	for _, c := range r.Components {
		add(projectCopyOr(filepath.Join(a.ComponentsDir, ComponentFile(c)), func() string { return ComponentDockerfile(c) }))
		targets = append(targets, c.Name)
	}
	return render("release_dockerfile", tmpl.Vars{
		"SYNTAX": Syntax, "releaseName": ReleaseName(r), "release.env": r.Env,
		"targets": strings.Join(targets, ", "), "runtimeSettings": runtimeSettings(r.Env), "resources": strings.Join(parts, "\n\n"),
	})
}

func GenReleaseDockerfile(a appdata.AppData, r Release) ([]string, error) {
	return generateOnce(ReleaseDir(a, r), ReleaseName(r)+".dockerfile", selfContainedDockerfile(a, r), "gen_release_dockerfile")
}

var providers = map[string]func(appdata.AppData, Release, string) string{"gcp": tfGcp, "aws": tfAws, "azure": tfAzure}

// GenReleaseTerraform: main.tf in the release's own folder, docker/build/<env>/<env>__<components>__<cloud>/,
// written once unless force replaces the one that is there
func GenReleaseTerraform(a appdata.AppData, r Release, cloud string, force bool) ([]string, error) {
	write := generateOnce
	if force {
		write = generate
	}
	return write(TerraformDir(a, r, cloud), "main.tf", providers[cloud](a, r, ReleaseName(r)), "gen_release_terraform")
}

func terraformFiles(a appdata.AppData, r Release, cloud string, force bool) ([]string, error) {
	tf, err := GenReleaseTerraform(a, r, cloud, force)
	if err != nil {
		return nil, err
	}
	vars, err := GenReleaseTfvars(a, r, cloud)
	if err != nil {
		return nil, err
	}
	return append(tf, vars...), nil
}

var Platforms = []string{"android", "ios"}

// namedOrAllButMobile: the named components, in declaration order; with none named every component
// but the mobile apps
func namedOrAllButMobile(cs []Component, names []string) []Component {
	if len(names) > 0 {
		return filter(cs, func(c Component) bool { return has(names, c.Name) })
	}
	return filter(cs, func(c Component) bool { return c.Kind != "mobile" })
}

// mobileReleaseError: a mobile app is compiled alone, for one platform, and is never deployed to a cloud
func mobileReleaseError(cs []Component, cloud string) string {
	mobile := Mobiles(cs)
	if len(mobile) == 0 {
		return ""
	}
	if len(cs) > 1 {
		names := []string{}
		for _, m := range mobile {
			names = append(names, m.Name)
		}
		return strings.Join(names, ", ") + ": a mobile app is released on its own (immutable -release <env> " + mobile[0].Name + " [android|ios]), never with other components."
	}
	if cloud != "" {
		return mobile[0].Name + ": a mobile app is compiled to an .apk/.aab, not deployed: leave out -cloud."
	}
	return ""
}

func publicReleaseError(a appdata.AppData, r Release) string {
	if r.IsPublic && len(r.Components) > 0 && len(endpointsOf(a, r)) == 0 {
		return "-public opens APIs and UIs, and this release has none."
	}
	return ""
}

// iosStepsOnMac: iOS needs macOS and Xcode, so no dockerfile: the steps to run on a Mac
func iosStepsOnMac(c Component) []string {
	return []string{
		"iOS builds need macOS and Xcode; there is no dockerfile for them. On a Mac:",
		"  cd apps/" + c.App,
		"  npx expo prebuild --platform ios --clean",
		"  cd ios && pod install",
		"  xcodebuild -workspace *.xcworkspace -scheme " + c.App + " -configuration Release -archivePath build/" + c.App + ".xcarchive archive",
		"Sign and upload the archive from Xcode's Organizer, with the team set in ios/ (or app.json's ios.bundleIdentifier).",
	}
}

type Result struct {
	Release Release
	Files   []string
	Error   string
	Notes   []string
}

// Opts ports ReleaseOpts; "" is no cloud, and the platform is android unless it says ios.
type Opts struct {
	Names           []string
	Cloud, Platform string
	// IsPublic lets anyone call its APIs once deployed; Force replaces the main.tf that is there
	IsPublic, Force bool
}

// Run ports release: docker/build/<env>/<env>__<components>.dockerfile, and for a cloud
// <env>__<components>__<cloud>/main.tf with its .auto.tfvars. Each is written only when new; Force
// replaces main.tf, never the .auto.tfvars, which holds the developer's values. When no component
// matches, nothing is written.
func Run(a appdata.AppData, env string, o Opts) (Result, error) {
	cloud := o.Cloud
	r := Release{Env: env, Components: namedOrAllButMobile(GetComponents(a), o.Names), IsPublic: o.IsPublic}
	e := mobileReleaseError(r.Components, cloud)
	if e == "" {
		e = publicReleaseError(a, r)
	}
	if e != "" {
		return Result{Release: r, Files: []string{}, Error: e, Notes: []string{}}, nil
	}
	if len(r.Components) == 0 {
		return Result{Release: r, Files: []string{}, Notes: []string{}}, nil
	}
	if r.Components[0].Kind == "mobile" && o.Platform == "ios" {
		return Result{Release: r, Files: []string{}, Notes: iosStepsOnMac(r.Components[0])}, nil
	}
	files, err := GenReleaseDockerfile(a, r)
	if err != nil {
		return Result{}, err
	}
	if cloud != "" {
		tf, err := terraformFiles(a, r, cloud, o.Force)
		if err != nil {
			return Result{}, err
		}
		files = append(files, tf...)
	}
	return Result{Release: r, Files: files, Notes: []string{}}, nil
}
