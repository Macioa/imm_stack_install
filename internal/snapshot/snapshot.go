// Package snapshot holds the cached output of `immutable -init` and rewrites it for a new project.
//
// The bundler runs the real TS init with the sentinel name below, so every case form of
// the project name is a distinct token, and records the staging path it ran in.
package snapshot

import (
	"bytes"
	crand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/names"
)

const Sentinel = "zqx_sentinel"

// Manifest is snapshot/manifest.json, written by the bundler.
type Manifest struct {
	Sentinel   string            `json:"sentinel"`
	StagingDir string            `json:"staging_dir"` // parent dir the TS init ran in
	Source     map[string]string `json:"source"`      // repo, branch, commit
	Overlays   []string          `json:"overlays"`    // e.g. "sqlite"
	Toolchain  string            `json:"toolchain"`   // mix_build key, e.g. elixir-1.20.5-otp29
	Secrets    []string          `json:"secrets"`     // per-project secrets phx.new wrote; replaced at init
}

func ReadManifest() (Manifest, error) {
	var m Manifest
	raw, err := os.ReadFile(filepath.Join(home.Snapshot(), "manifest.json"))
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(raw, &m)
}

// Forms lists every case form of a snake name, sentinel forms map 1:1 onto project forms.
func Forms(snake string) []string {
	camel := names.ToUpperCamel(snake)
	return []string{
		camel,                               // ZqxSentinel
		names.ToLowerCamel(camel),           // zqxSentinel
		strings.ToUpper(snake),              // ZQX_SENTINEL
		snake,                               // zqx_sentinel
		strings.ReplaceAll(snake, "_", "-"), // zqx-sentinel
		strings.ReplaceAll(snake, "_", ""),  // zqxsentinel
	}
}

// Replacer maps sentinel name forms and the staging umbrella path onto the new project.
func Replacer(m Manifest, project, umbrella string) *strings.Replacer {
	return strings.NewReplacer(replacerPairs(m, project, umbrella)...)
}

func replacerPairs(m Manifest, project, umbrella string) []string {
	from, to := Forms(m.Sentinel), Forms(project)
	pairs := []string{}
	for _, staging := range stagingUmbrellas(m) {
		pairs = append(pairs,
			strings.ReplaceAll(staging, `\`, "/"), filepath.ToSlash(umbrella),
			staging, umbrella,
			strings.ReplaceAll(staging, `\`, `\\`), strings.ReplaceAll(umbrella, `\`, `\\`),
		)
	}
	// The folder the umbrella was made in (the init history's cwd), after every umbrella path
	for _, staging := range stagingUmbrellas(m) {
		parent, into := staging[:len(staging)-len(m.Sentinel+"_umbrella")-1], filepath.Dir(umbrella)
		pairs = append(pairs,
			strings.ReplaceAll(parent, `\`, "/"), filepath.ToSlash(into),
			parent, into,
			strings.ReplaceAll(parent, `\`, `\\`), strings.ReplaceAll(into, `\`, `\\`),
		)
	}
	for i := range from {
		pairs = append(pairs, from[i], to[i])
	}
	// Quoted, so only the secret value itself is replaced, never matching code text
	for _, secret := range m.Secrets {
		pairs = append(pairs, `"`+secret+`"`, `"`+Fresh(secret)+`"`)
	}
	return pairs
}

// stagingUmbrellas lists every umbrella path the bundler ran in: one init run per variant, each
// in <work>/runs/<variant>. StagingDir is the base (Postgres) run; each overlay ran beside it, and
// its files (and the post-init files cached from it) hold that sibling's path. The paths keep the
// bundler's own separators, whatever OS reads them.
func stagingUmbrellas(m Manifest) []string {
	cut := strings.LastIndexAny(m.StagingDir, `/\`)
	if cut < 0 {
		return []string{m.StagingDir + "/" + m.Sentinel + "_umbrella"}
	}
	runs, sep := m.StagingDir[:cut+1], m.StagingDir[cut:cut+1]
	out, seen := []string{}, map[string]bool{}
	for _, variant := range append([]string{m.StagingDir[cut+1:]}, m.Overlays...) {
		if !seen[variant] {
			out = append(out, runs+variant+sep+m.Sentinel+"_umbrella")
		}
		seen[variant] = true
	}
	return out
}

// Copy writes src into dest, renaming paths and contents with r. Binary files copy as-is.
func Copy(src, dest string, r *strings.Replacer) error {
	jobs := make(chan [2]string, 256)
	errs := make(chan error, 1)
	var wg sync.WaitGroup
	for range runtime.NumCPU() * 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if err := copyFile(j[0], j[1], r); err != nil {
					select {
					case errs <- err:
					default:
					}
				}
			}
		}()
	}
	walkErr := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dest, r.Replace(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		jobs <- [2]string{path, target}
		return nil
	})
	close(jobs)
	wg.Wait()
	select {
	case err := <-errs:
		return err
	default:
		return walkErr
	}
}

func copyFile(src, dest string, r *strings.Replacer) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	info, _ := os.Stat(src)
	out := raw
	if !isBinary(raw) {
		out = []byte(r.Replace(string(raw)))
	}
	return os.WriteFile(dest, out, info.Mode().Perm()|0o200)
}

func isBinary(b []byte) bool { return bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 }

// ApplyOverlay copies overlay/files over dest and removes overlay/deleted.txt entries.
func ApplyOverlay(name, dest string, r *strings.Replacer) error {
	dir := filepath.Join(home.Snapshot(), "overlays", name)
	if err := Copy(filepath.Join(dir, "files"), dest, r); err != nil && !os.IsNotExist(err) {
		return err
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "deleted.txt"))
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			_ = os.RemoveAll(filepath.Join(dest, r.Replace(filepath.FromSlash(line))))
		}
	}
	return nil
}

// LinkTree hardlinks every file under src into dest, copying when links are not possible.
func LinkTree(src, dest string) error { return walkTree(src, dest, true) }

// CopyTree copies every file under src into dest, so dest shares nothing with src.
func CopyTree(src, dest string) error {
	if runtime.GOOS == "windows" && robocopy(src, dest) == nil {
		return nil
	}
	return walkTree(src, dest, false)
}

// robocopy copies a tree with Windows' own tool. The virus scanner holds up every file an unknown
// program writes: 7,500 files take this tool 35 s and robocopy 2 s. /SL keeps symlinks as links.
func robocopy(src, dest string) error {
	err := exec.Command("robocopy", src, dest, "/E", "/SL", "/MT:32", "/R:2", "/W:1", "/NFL", "/NDL", "/NJH", "/NJS", "/NP").Run()
	var exit *exec.ExitError
	// Below 8 are its ways to say copied, or nothing to do
	if errors.As(err, &exit) && exit.ExitCode() < 8 {
		return nil
	}
	return err
}

// treeWorkers: a copy mostly waits for the disk and, on Windows, for the virus scan of each new file.
const treeWorkers = 32

func walkTree(src, dest string, link bool) error {
	type file struct{ from, to string }
	files := []file{}
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dest, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		// mix links priv/src to ../../../../deps/<dep>/...: keep the relative symlink (macOS link()
		// follows symlinks, so a hardlink would point at the bundle's missing target)
		if d.Type()&fs.ModeSymlink != 0 {
			target2, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(target2, target)
		}
		files = append(files, file{path, target})
		return nil
	})
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	errs := make([]error, treeWorkers)
	for w := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := w; i < len(files) && errs[w] == nil; i += treeWorkers {
				if link && os.Link(files[i].from, files[i].to) == nil {
					continue
				}
				errs[w] = plainCopy(files[i].from, files[i].to)
			}
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

// plainCopy copies one file and keeps its mode, so executables stay executable.
func plainCopy(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

const alnum = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
const hexChars = "0123456789abcdef"

// Fresh returns a random value shaped like secret: same length, hex stays hex, others base62
// (plus + / for base64 secrets), so every project gets its own keys and salts.
func Fresh(secret string) string {
	charset := alnum
	switch {
	case strings.Trim(secret, hexChars) == "":
		charset = hexChars
	case strings.ContainsAny(secret, "+/"):
		charset = alnum + "+/"
	}
	b := make([]byte, len(secret))
	_, _ = crand.Read(b)
	for i := range b {
		b[i] = charset[int(b[i])%len(charset)]
	}
	return string(b)
}

// GenFiles lists a cached post-init command's new files (slash paths relative to the umbrella).
func GenFiles(database, name string) (string, []string, error) {
	root := filepath.Join(home.Snapshot(), "gens", database, name, "files")
	out := []string{}
	// Projects made with -init -sqlite before it was removed
	if database != "postgres" {
		return root, nil, fmt.Errorf("-%s supports Postgres projects only, and this one uses %s", name, database)
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	return root, out, err
}

// CopyFile writes one cached file to dest with r applied (binary files copy as-is).
func CopyFile(src, dest string, r *strings.Replacer) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	return copyFile(src, dest, r)
}

// WithPairs extends the snapshot replacer with extra old/new pairs (checked first).
func WithPairs(m Manifest, project, umbrella string, extra ...string) *strings.Replacer {
	return strings.NewReplacer(append(extra, replacerPairs(m, project, umbrella)...)...)
}
