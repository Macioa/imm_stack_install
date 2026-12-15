package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestImmgitAsset(t *testing.T) {
	cases := map[[2]string]string{
		{"windows", "amd64"}: "immgit_windows_amd64.exe",
		{"linux", "arm64"}:   "immgit_linux_arm64",
		{"darwin", "arm64"}:  "immgit_darwin_arm64",
	}
	for in, want := range cases {
		if got := immgitAsset(in[0], in[1]); got != want {
			t.Errorf("immgitAsset(%s, %s) = %s, want %s", in[0], in[1], got, want)
		}
	}
}

func TestInstallImmgit(t *testing.T) {
	want := "/v9.9.9/" + immgitAsset(runtime.GOOS, runtime.GOARCH)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != want {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("binary"))
	}))
	defer srv.Close()
	old := immgitReleases
	immgitReleases = srv.URL
	defer func() { immgitReleases = old }()

	bin := t.TempDir()
	if err := installImmgit("v9.9.9", bin); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(bin, immgitBin(runtime.GOOS)))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		t.Fatal("immgit is not executable")
	}
	if err := installImmgit("v0.0.0", t.TempDir()); err == nil {
		t.Fatal("want an error for a missing release")
	}
	if err := installImmgit("", t.TempDir()); err == nil {
		t.Fatal("want an error for a missing pin")
	}
}
