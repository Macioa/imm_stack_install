package snapshot

import (
	"path/filepath"
	"strings"
	"testing"
)

// Every variant's staging umbrella (the base run and each overlay's sibling run) becomes the
// project's own path, in forward-slash, native and JSON-escaped form.
func TestReplacerRewritesEveryVariantPath(t *testing.T) {
	umbrella := filepath.Join(t.TempDir(), "shop_umbrella")
	slash, escaped := filepath.ToSlash(umbrella), strings.ReplaceAll(umbrella, `\`, `\\`)
	cases := []struct{ name, staging, in, want string }{
		{"windows base, slashes", `C:\Temp\b\runs\postgres`,
			"symlinkSync('C:/Temp/b/runs/postgres/zqx_sentinel_umbrella/apps/node_modules',",
			"symlinkSync('" + slash + "/apps/node_modules',"},
		{"windows overlay, slashes", `C:\Temp\b\runs\postgres`,
			"symlinkSync('C:/Temp/b/runs/sqlite/zqx_sentinel_umbrella/apps/node_modules',",
			"symlinkSync('" + slash + "/apps/node_modules',"},
		{"windows overlay, native", `C:\Temp\b\runs\postgres`,
			`cd C:\Temp\b\runs\sqlite\zqx_sentinel_umbrella`, "cd " + umbrella},
		{"windows overlay, escaped", `C:\Temp\b\runs\postgres`,
			`"C:\\Temp\\b\\runs\\sqlite\\zqx_sentinel_umbrella\\mix.exs"`, `"` + escaped + `\\mix.exs"`},
		{"windows base, escaped", `C:\Temp\b\runs\postgres`,
			`"C:\\Temp\\b\\runs\\postgres\\zqx_sentinel_umbrella\\mix.exs"`, `"` + escaped + `\\mix.exs"`},
		{"linux base", "/tmp/b/runs/postgres",
			"cd /tmp/b/runs/postgres/zqx_sentinel_umbrella && mix", "cd " + slash + " && mix"},
		{"linux overlay", "/tmp/b/runs/postgres",
			"symlinkSync('/tmp/b/runs/sqlite/zqx_sentinel_umbrella/apps/node_modules',",
			"symlinkSync('" + slash + "/apps/node_modules',"},
		{"windows overlay run folder, escaped", `C:\Temp\b\runs\postgres`,
			`"cwd": "C:\\Temp\\b\\runs\\sqlite"`, `"cwd": "` + strings.ReplaceAll(filepath.Dir(umbrella), `\`, `\\`) + `"`},
		{"linux run folder", "/tmp/b/runs/postgres",
			"cwd: /tmp/b/runs/postgres;", "cwd: " + filepath.ToSlash(filepath.Dir(umbrella)) + ";"},
		{"names outside a path", "/tmp/b/runs/postgres",
			"ZqxSentinel.Repo zqx_sentinel_web", "Shop.Repo shop_web"},
	}
	for _, c := range cases {
		m := Manifest{Sentinel: Sentinel, StagingDir: c.staging, Overlays: []string{"sqlite"}}
		if got := Replacer(m, "shop", umbrella).Replace(c.in); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

func TestStagingUmbrellas(t *testing.T) {
	got := stagingUmbrellas(Manifest{Sentinel: Sentinel, StagingDir: "/w/runs/postgres", Overlays: []string{"sqlite", "postgres"}})
	want := []string{"/w/runs/postgres/zqx_sentinel_umbrella", "/w/runs/sqlite/zqx_sentinel_umbrella"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %v, want %v", got, want)
	}
}
