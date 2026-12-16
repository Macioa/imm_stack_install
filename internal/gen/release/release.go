package release

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports generators/release/gen_release_dockerfile.ts, gen_release_terraform.ts and
// composite/release/release.ts.

type Release struct {
	Env        string
	Components []Component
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

// readOr: the project's own copy when there is one, so changes made to it are released
func readOr(file string, fallback func() string) string {
	if raw, err := os.ReadFile(file); err == nil {
		return string(raw)
	}
	return fallback()
}

func withoutSyntax(dockerfile string) string {
	return strings.TrimSpace(strings.Replace(dockerfile, Syntax+"\n", "", 1))
}

// sharedFiles: shared files whose stages these components build FROM (Mailpit is dev only)
func sharedFiles(cs []Component) []sharedFile {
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

func releaseDockerfile(a appdata.AppData, r Release) string {
	parts, targets := []string{}, []string{}
	for _, f := range sharedFiles(r.Components) {
		parts = append(parts, withoutSyntax(readOr(filepath.Join(a.SharedDir, f.file), func() string { return sharedContent(f) })))
	}
	for _, c := range r.Components {
		parts = append(parts, withoutSyntax(readOr(filepath.Join(a.ComponentsDir, ComponentFile(c)), func() string { return ComponentDockerfile(c) })))
		targets = append(targets, c.Name)
	}
	return render("release_dockerfile", tmpl.Vars{
		"SYNTAX": Syntax, "releaseName": ReleaseName(r), "release.env": r.Env,
		"targets": strings.Join(targets, ", "), "resources": strings.Join(parts, "\n\n"),
	})
}

func GenReleaseDockerfile(a appdata.AppData, r Release) ([]string, error) {
	return generateOnce(ReleaseDir(a, r), ReleaseName(r)+".dockerfile", releaseDockerfile(a, r), "gen_release_dockerfile")
}

var providers = map[string]func(appdata.AppData, Release, string) string{"gcp": tfGcp, "aws": tfAws, "azure": tfAzure}

// GenReleaseTerraform: main.tf in the release's own folder, docker/build/<env>/<env>__<components>__<cloud>/
func GenReleaseTerraform(a appdata.AppData, r Release, cloud string) ([]string, error) {
	return generateOnce(TerraformDir(a, r, cloud), "main.tf", providers[cloud](a, r, ReleaseName(r)), "gen_release_terraform")
}

func terraformFiles(a appdata.AppData, r Release, cloud string) ([]string, error) {
	tf, err := GenReleaseTerraform(a, r, cloud)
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

// pick: the named components, in declaration order; with none named every component but the mobile apps
func pick(cs []Component, names []string) []Component {
	if len(names) > 0 {
		return filter(cs, func(c Component) bool { return has(names, c.Name) })
	}
	return filter(cs, func(c Component) bool { return c.Kind != "mobile" })
}

// mobileError: a mobile app is compiled alone, for one platform, and is never deployed to a cloud
func mobileError(cs []Component, cloud string) string {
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

// iosSteps: iOS needs macOS and Xcode, so no dockerfile: the steps to run on a Mac
func iosSteps(c Component) []string {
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

// Run ports release: docker/build/<env>/<env>__<components>.dockerfile, and for a cloud
// <env>__<components>__<cloud>/main.tf with its .auto.tfvars. Each is written only when new.
// When no component matches, nothing is written.
func Run(a appdata.AppData, env string, names []string, cloud, platform string) (Result, error) {
	r := Release{env, pick(GetComponents(a), names)}
	if e := mobileError(r.Components, cloud); e != "" {
		return Result{Release: r, Files: []string{}, Error: e, Notes: []string{}}, nil
	}
	if len(r.Components) == 0 {
		return Result{Release: r, Files: []string{}, Notes: []string{}}, nil
	}
	if r.Components[0].Kind == "mobile" && platform == "ios" {
		return Result{Release: r, Files: []string{}, Notes: iosSteps(r.Components[0])}, nil
	}
	files, err := GenReleaseDockerfile(a, r)
	if err != nil {
		return Result{}, err
	}
	if cloud != "" {
		tf, err := terraformFiles(a, r, cloud)
		if err != nil {
			return Result{}, err
		}
		files = append(files, tf...)
	}
	return Result{Release: r, Files: files, Notes: []string{}}, nil
}
