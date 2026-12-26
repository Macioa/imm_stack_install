// Package install streams the prebuilt bundle into the tool home with a progress bar.
//
// The bundle is one tar.gz per OS/arch: toolchain (Erlang, Elixir, Node, pnpm, agentsync, immgit),
// hex/mix homes, mix deps, prebuilt dep beams, the pnpm store and the init snapshot.
// It is extracted while it downloads, so nothing is written to disk twice.
package install

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Macioa/imm_stack_install/internal/agents"
	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/progress"
	"github.com/Macioa/imm_stack_install/internal/settings"
	"github.com/Macioa/imm_stack_install/versions"
)

const releases = "https://github.com/Macioa/imm_stack_install/releases/download/"

// DefaultBaseURL is this port's own GitHub Release, bundles-<short sha of the ported commit>: a
// bundle's pins have to match the generators in the binary, so an older binary keeps its own.
// Override with IMM_STACK_BUNDLE_URL, the bundle_url setting or -install -url.
var DefaultBaseURL = releases + "bundles-" + versions.PortCommit()[:7]

// DevkitBaseURL is the "bundles" release: the dev kit is the same for every port.
const DevkitBaseURL = releases + "bundles"

func BundleName() string {
	return fmt.Sprintf("imm_stack_bundle_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
}

// BaseURL resolves where bundles live: IMM_STACK_BUNDLE_URL, the bundle_url setting, then the
// bundles release (file:// of ./dist next to the binary only if the default is cleared).
func BaseURL() string {
	for _, v := range []string{os.Getenv("IMM_STACK_BUNDLE_URL"), settings.Get("bundle_url"), DefaultBaseURL} {
		if v != "" {
			return strings.TrimRight(v, "/")
		}
	}
	exe, _ := os.Executable()
	return "file://" + filepath.ToSlash(filepath.Join(filepath.Dir(exe), "dist"))
}

type Opts struct {
	BaseURL    string
	Force      bool
	AgentsOnly bool // skip the bundle, only set up coding agents
}

// Run downloads and extracts the bundle for this platform.
func Run(o Opts) error {
	base := o.BaseURL
	if base == "" {
		base = BaseURL()
	}
	installed := Installed()
	skip := o.AgentsOnly || (!o.Force && installed && Current(base+"/"+BundleName(), home.Root()))
	if skip && !o.AgentsOnly {
		fmt.Println("Already installed and current at " + home.Root() + " (use -force to reinstall)")
	}
	if !skip && installed && !o.Force {
		fmt.Println("Installed bundle is out of date; updating")
	}
	if page, err := progress.StartWeb("Immutable Stack install"); err != nil {
		fmt.Println("  progress page unavailable: " + err.Error())
	} else if page != "" {
		fmt.Println("  progress page " + page)
	}
	var err error
	if !skip {
		src := base + "/" + BundleName()
		fmt.Println("Installing Immutable Stack bundle")
		fmt.Println("  from " + src)
		fmt.Println("  to   " + home.Root())
		err = download(src, base)
	}
	if err == nil && !o.AgentsOnly {
		if hexErr := shareHexWithUserMix(); hexErr != nil {
			fmt.Println("Note: run mix local.hex before using mix yourself: " + hexErr.Error())
		}
	}
	if err == nil {
		fmt.Println("Setting up coding agents")
		agents.Setup()
	}
	progress.Complete(err)
	return err
}

// download streams the bundle into staging (unpacking as it arrives), checks it, then installs it.
func download(src, base string) error {
	body, size, err := open(src)
	if err != nil {
		return err
	}
	defer body.Close()
	want, _ := checksum(base)
	staging := home.Root() + ".partial"
	_ = os.RemoveAll(staging)
	bar := progress.New("  downloading and unpacking bundle", size)
	hash := sha256.New()
	if err := extract(io.TeeReader(bar.Reader(body), hash), staging); err != nil {
		return err
	}
	bar.Finish()
	if got := hex.EncodeToString(hash.Sum(nil)); want != "" && got != want {
		_ = os.RemoveAll(staging)
		return fmt.Errorf("checksum mismatch for %s: got %s want %s", BundleName(), got, want)
	}
	_ = os.WriteFile(stampFile(staging), []byte(want), 0o644)
	return swap(staging)
}

func Installed() bool {
	_, err := os.Stat(home.Manifest())
	return err == nil
}

// swap keeps settings across reinstalls and replaces the rest atomically.
func swap(staging string) error {
	if raw, err := os.ReadFile(home.Settings()); err == nil {
		_ = os.WriteFile(filepath.Join(staging, "settings.json"), raw, 0o600)
	}
	old := home.Root() + ".old"
	_ = os.RemoveAll(old)
	if _, err := os.Stat(home.Root()); err == nil {
		if err := os.Rename(home.Root(), old); err != nil {
			return err
		}
	}
	if err := os.Rename(staging, home.Root()); err != nil {
		return err
	}
	go os.RemoveAll(old)
	if err := progress.Step("  relocating toolchain", Relocate); err != nil {
		return err
	}
	if err := progress.Step("  installing immgit", LinkImmgit); err != nil {
		fmt.Println("Note: immgit was not installed (needed by the MCP git tool when gitDom is set):" + err.Error())
	}
	if err := progress.StepWithNote("  priming the package store", Prime); err != nil {
		fmt.Println("Note: priming the pnpm store failed, the first -init will be slower: " + err.Error())
	}
	fmt.Println("Installed.")
	return nil
}

func open(src string) (io.ReadCloser, int64, error) {
	u, err := url.Parse(src)
	if err != nil {
		return nil, 0, err
	}
	switch u.Scheme {
	case "file":
		path := strings.TrimPrefix(src, "file://")
		if runtime.GOOS == "windows" {
			path = strings.TrimPrefix(path, "/")
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, 0, err
		}
		info, _ := f.Stat()
		return f, info.Size(), nil
	default:
		resp, err := http.Get(src)
		if err != nil {
			return nil, 0, err
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			return nil, 0, fmt.Errorf("GET %s: %s", src, resp.Status)
		}
		return resp.Body, resp.ContentLength, nil
	}
}

// checksum reads <bundle>.sha256 next to the bundle when present.
func checksum(base string) (string, error) {
	body, _, err := open(base + "/" + BundleName() + ".sha256")
	if err != nil {
		return "", err
	}
	defer body.Close()
	raw, _ := io.ReadAll(body)
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return "", nil
	}
	return fields[0], nil
}

func extract(r io.Reader, dest string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		switch {
		case err == io.EOF:
			_, _ = io.Copy(io.Discard, r) // finish the hash
			return nil
		case err != nil:
			return err
		}
		if err := writeEntry(tr, h, dest); err != nil {
			return err
		}
	}
}

func writeEntry(tr *tar.Reader, h *tar.Header, dest string) error {
	target := filepath.Join(dest, filepath.FromSlash(h.Name))
	if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) {
		return fmt.Errorf("unsafe path in bundle: %s", h.Name)
	}
	switch h.Typeflag {
	case tar.TypeDir:
		return os.MkdirAll(target, 0o755)
	case tar.TypeSymlink:
		_ = os.MkdirAll(filepath.Dir(target), 0o755)
		return os.Symlink(h.Linkname, target)
	case tar.TypeReg:
		_ = os.MkdirAll(filepath.Dir(target), 0o755)
		f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(h.Mode)|0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, tr)
		f.Close()
		if err != nil {
			return err
		}
		modified := bundledTime(h)
		return os.Chtimes(target, modified, modified)
	}
	return nil
}

// bundledTime is the mtime an extracted file gets. pnpm re-hashes every store file modified after
// it last checked it, so fresh mtimes would re-verify the whole store. Bundles packed before the
// bundler rounded down hold times up to half a second late, so store files go back one second.
func bundledTime(h *tar.Header) time.Time {
	if strings.HasPrefix(h.Name, "pnpm_store/") {
		return h.ModTime.Add(-time.Second)
	}
	return h.ModTime
}
