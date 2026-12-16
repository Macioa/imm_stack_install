package versions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanDeclaredSplitsMainAndMobile(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "utils", "database.ts"), `const pg = { ectoSql: "~> 3.14" }; const lite = { ectoSql: "~> 3.15" };`)
	write(t, filepath.Join(src, "generators", "gen.ts"), `{:phoenix, "~> 1.8.17"}, {:error, "boom 1"}, "react-dom": "^19.3.1", "id": "1", run("npx oxfmt@0.80.0")`+"\n"+`const OXFMT = "oxfmt@0.80.0";`)
	write(t, filepath.Join(src, "composite", "add_mobile", "index.ts"), `const CREATE_EXPO_APP = "create-expo-app@5.0.0"; "expo": "~58.0.0"`)
	write(t, filepath.Join(src, "generators", "gen.test.ts"), `{:skipped, "~> 9.9"}`)
	dirs := []string{"utils", "generators", "composite"}
	mobile := func(rel string) bool { return strings.Contains(rel, "add_mobile") }
	hex, npm, tools := ScanDeclared(src, dirs, func(rel string) bool { return !mobile(rel) })
	if hex["ecto_sql"] != "~> 3.14, ~> 3.15" || hex["phoenix"] != "~> 1.8.17" || hex["error"] != "" || hex["skipped"] != "" {
		t.Errorf("hex: %v", hex)
	}
	if npm["react-dom"] != "^19.3.1" || npm["id"] != "" || npm["expo"] != "" {
		t.Errorf("npm: %v", npm)
	}
	if tools["oxfmt"] != "0.80.0" {
		t.Errorf("tools: %v", tools)
	}
	_, expoNpm, expoTools := ScanDeclared(src, dirs, mobile)
	if expoTools["create-expo-app"] != "5.0.0" || expoNpm["expo"] != "~58.0.0" {
		t.Errorf("expo: %v %v", expoNpm, expoTools)
	}
}

func TestLockfiles(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "mix.lock"), `%{
  "bandit": {:hex, :bandit, "1.10.2", "abc", [:mix], [], "hexpm", "def"},
  "imm_queue": {:git, "https://example.com/q.git", "abc", []},
}`)
	write(t, filepath.Join(dir, "pnpm-lock.yaml"), "lockfileVersion: '9.0'\n\nimporters:\n\n  .:\n    dependencies:\n      react:\n        specifier: ^19\n        version: 19.3.1\n\npackages:\n\n  react@19.3.1:\n    resolution: {integrity: x}\n\n  '@types/react@19.3.3':\n    resolution: {integrity: y}\n\n  vite@8.4.1(@types/node@24.10.0):\n    resolution: {integrity: z}\n\n  react@18.3.1:\n    resolution: {integrity: w}\n\nsnapshots:\n\n  notapkg@1.0.0: {}\n")
	hex := MixLock(filepath.Join(dir, "mix.lock"))
	if hex["bandit"] != "1.10.2" || len(hex) != 1 {
		t.Errorf("mix.lock: %v", hex)
	}
	npm := PnpmLock(filepath.Join(dir, "pnpm-lock.yaml"))
	if npm["react"] != "18.3.1, 19.3.1" || npm["@types/react"] != "19.3.3" || npm["vite"] != "8.4.1" || npm["notapkg"] != "" {
		t.Errorf("pnpm-lock: %v", npm)
	}
}

func TestSetEntryKeepsOtherPlatforms(t *testing.T) {
	root := t.TempDir()
	if err := SetEntry(root, BundleMain, "linux_amd64", Bundle{Meta: BundleMeta{Source: "a"}}); err != nil {
		t.Fatal(err)
	}
	if err := SetEntry(root, BundleMain, "windows_amd64", Bundle{Meta: BundleMeta{Source: "b"}}); err != nil {
		t.Fatal(err)
	}
	all := Platforms[Bundle]{}
	err := Read(root, BundleMain, &all)
	if err != nil || all.Platforms["linux_amd64"].Meta.Source != "a" || all.Platforms["windows_amd64"].Meta.Source != "b" || all.Meta.Description == "" || all.Meta.LastRun["windows_amd64"] == "" {
		t.Errorf("entries: %v %v", all, err)
	}
}

// The committed records must parse and name a full commit (the bundler and release.yml read it).
func TestCommittedRecords(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, name := range []string{PortMain, PortExpo} {
		p, err := ReadPort(root, name)
		if err != nil || len(p.Meta.Commit) != 40 || p.Meta.Description == "" {
			t.Errorf("%s: meta %+v err %v", name, p.Meta, err)
		}
	}
	main, _ := ReadPort(root, PortMain)
	if main.Toolchain["PNPM_VERSION"] == "" || len(main.Hex) == 0 || len(main.Npm) == 0 {
		t.Errorf("port_main.json is missing pins: %+v", main)
	}
	bundles := Platforms[Bundle]{}
	devkits := Platforms[DevkitEntry]{}
	if err := Read(root, BundleMain, &bundles); err != nil {
		t.Error(err)
	}
	if err := Read(root, BundleExpo, &Platforms[Bundle]{}); err != nil {
		t.Error(err)
	}
	if err := Read(root, Devkit, &devkits); err != nil {
		t.Error(err)
	}
	for name, desc := range map[string]string{BundleMain: bundles.Meta.Description, Devkit: devkits.Meta.Description} {
		if desc != Descriptions[name] {
			t.Errorf("%s meta.description differs from versions.Descriptions", name)
		}
	}
	if w := bundles.Platforms["windows_amd64"]; w.Meta.Source == "" || len(w.Hex) == 0 {
		t.Errorf("bundle_main.json windows_amd64: %+v", w.Meta)
	}
	if w := devkits.Platforms["windows_amd64"]; w.Meta.SHA256 == "" || len(w.Apps) == 0 {
		t.Errorf("devkit.json windows_amd64: %+v", w.Meta)
	}
}
