package release

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/initdocker"
)

// testdata/golden holds what the TS generators write for the project in testdata/fixture:
// testdata/ts_golden.ts renders it from an extract of the ported ImmutableStack commit. The Go
// port must write the same bytes.

var cloudNames = []string{"web", "api", "ui", "auth_db", "orders_queue", "order_worker"}

// publicNames: two endpoints and their databases, released with -public
var publicNames = []string{"web", "auth", "ui", "db"}

// Kept in step with RELEASES in testdata/ts_golden.ts
var goldenReleases = []struct {
	env    string
	names  []string
	cloud  string
	public bool
}{
	{"prod", nil, "", false},
	{"prod", cloudNames, "aws", false},
	{"prod", cloudNames, "gcp", false},
	{"prod", cloudNames, "azure", false},
	{"staging", cloudNames, "aws", false},
	{"staging", cloudNames, "gcp", false},
	{"staging", cloudNames, "azure", false},
	{"dev", []string{"web", "db"}, "", false},
	{"prod", []string{"order_worker"}, "aws", false},
	{"prod", []string{"mobile"}, "", false},
	{"prod", publicNames, "aws", true},
	{"prod", publicNames, "gcp", true},
	{"prod", publicNames, "azure", true},
	{"qa", cloudNames, "azure", false},
	{"qa", []string{"order_worker"}, "azure", false},
}

func readLF(t *testing.T, file string) string {
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

func copyTree(t *testing.T, from, to string) {
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		return os.WriteFile(filepath.Join(to, rel), []byte(readLF(t, path)), 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func files(t *testing.T, root string) []string {
	out := []string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, path)
			out = append(out, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func goldenProject(t *testing.T) appdata.AppData {
	// No gitDom setting: the README has no repository links, as in the golden
	t.Setenv("IMM_STACK_HOME", t.TempDir())
	dir := t.TempDir()
	copyTree(t, filepath.Join("testdata", "fixture"), dir)
	return appdata.FromCamel("MyApp", dir, "postgres")
}

func TestMatchesTS(t *testing.T) {
	a := goldenProject(t)
	// Releases first: with no docker/shared or docker/components yet, they inline the templates
	for _, r := range goldenReleases {
		if res, err := Run(a, r.env, Opts{Names: r.names, Cloud: r.cloud, Platform: "android", IsPublic: r.public}); err != nil || res.Error != "" {
			t.Fatal(r, err, res.Error)
		}
	}
	if err := initdocker.SyncDocker(a); err != nil {
		t.Fatal(err)
	}
	if _, err := GenDockerShared(a); err != nil {
		t.Fatal(err)
	}
	if _, err := GenDockerSharedMobile(a); err != nil {
		t.Fatal(err)
	}

	golden := filepath.Join("testdata", "golden")
	want := files(t, golden)
	for _, file := range want {
		if got, exp := readLF(t, filepath.Join(a.UmbrellaDir, file)), readLF(t, filepath.Join(golden, file)); got != exp {
			t.Errorf("%s differs from the TS output:\n%s", file, firstDiff(got, exp))
		}
	}
	if got := files(t, a.DockerDir); len(got) != len(want)-1 {
		t.Errorf("docker/ holds %d files, the TS wrote %d:\n%s", len(got), len(want)-1, strings.Join(got, "\n"))
	}
}

func firstDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(g) || i < len(w); i++ {
		gl, wl := "<end>", "<end>"
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if gl != wl {
			return "line " + itoa(i+1) + "\n got: " + gl + "\nwant: " + wl
		}
	}
	return ""
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}
