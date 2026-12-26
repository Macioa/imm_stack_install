// Package knowngood ports ImmutableStack's utils/known_good_locks.ts and runners/install.ts: before
// every mix deps.get and pnpm install, the project's mix.lock and pnpm-lock.yaml are seeded with the
// tested versions from known_good/ (copied verbatim from ImmutableStack on each port), so resolution
// picks the versions the bundle's offline caches hold instead of the newest the registry lists.
package knowngood

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/progress"
	"github.com/Macioa/imm_stack_install/internal/run"
)

//go:embed known_good/mix.lock
var knownMixLock string

//go:embed known_good/pnpm-lock.yaml
var knownPnpmLock string

var (
	mixEntry    = regexp.MustCompile(`(?m)^ {2}"([^"]+)": (\{.*\}),$`)
	depTuple    = regexp.MustCompile(`\{:(\w+), "[^"]*", \[([^\]]*)\]\}`)
	declaredDep = regexp.MustCompile(`\{:(\w+),`)
	pnpmSecs    = []string{"packages", "snapshots"}
)

type entries struct {
	names  []string
	values map[string]string
}

func readIfExists(file string) string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	return string(raw)
}

func mixEntries(lock string) entries {
	e := entries{values: map[string]string{}}
	for _, m := range mixEntry.FindAllStringSubmatch(lock, -1) {
		if _, ok := e.values[m[1]]; !ok {
			e.names = append(e.names, m[1])
		}
		e.values[m[1]] = m[2]
	}
	return e
}

func renderMixLock(values map[string]string) string {
	names := make([]string, 0, len(values))
	for n := range values {
		names = append(names, n)
	}
	sort.Strings(names)
	lines := make([]string, len(names))
	for i, n := range names {
		lines[i] = `  "` + n + `": ` + values[n] + ","
	}
	return "%{\n" + strings.Join(lines, "\n") + "\n}\n"
}

func requiredDeps(entry string) []string {
	out := []string{}
	for _, m := range depTuple.FindAllStringSubmatch(entry, -1) {
		if !strings.Contains(m[2], "optional: true") {
			out = append(out, m[1])
		}
	}
	return out
}

// withRequired adds name and, recursively, its required deps, when known lists it.
func withRequired(known entries, found map[string]bool, order *[]string, name string) {
	if _, ok := known.values[name]; found[name] || !ok {
		return
	}
	found[name] = true
	*order = append(*order, name)
	for _, dep := range requiredDeps(known.values[name]) {
		withRequired(known, found, order, dep)
	}
}

func mixFiles(umbrella string) []string {
	files := []string{filepath.Join(umbrella, "mix.exs"), filepath.Join(umbrella, "config", "config.exs")}
	apps, _ := os.ReadDir(filepath.Join(umbrella, "apps"))
	for _, app := range apps {
		files = append(files, filepath.Join(umbrella, "apps", app.Name(), "mix.exs"))
	}
	return files
}

// SeedMixLock adds to <umbrella>/mix.lock every known-good entry a declared dep (and the deps it
// requires) needs and the lock lacks. It returns the names added.
func SeedMixLock(umbrella string) []string {
	file := filepath.Join(umbrella, "mix.lock")
	project, known := mixEntries(readIfExists(file)), mixEntries(knownMixLock)
	found, order := map[string]bool{}, []string{}
	for _, f := range mixFiles(umbrella) {
		for _, m := range declaredDep.FindAllStringSubmatch(readIfExists(f), -1) {
			withRequired(known, found, &order, m[1])
		}
	}
	missing := []string{}
	for _, n := range order {
		if _, ok := project.values[n]; !ok {
			missing = append(missing, n)
		}
	}
	if len(missing) == 0 {
		return missing
	}
	for _, n := range missing {
		project.values[n] = known.values[n]
	}
	_ = os.WriteFile(file, []byte(renderMixLock(project.values)), 0o644)
	return missing
}

// pnpmSection is the text after "<section>:\n" up to the next line that starts with a non-space.
func pnpmSection(lock, section string) string {
	loc := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(section) + `:\n`).FindStringIndex(lock)
	if loc == nil {
		return ""
	}
	rest := lock[loc[1]:]
	for i := 0; i < len(rest); i++ {
		if (i == 0 || rest[i-1] == '\n') && !isSpace(rest[i]) {
			return rest[:i]
		}
	}
	return rest
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}

// pnpmBlocks splits a section at each line that starts with two spaces and a non-space.
func pnpmBlocks(text string) ([]string, map[string]string) {
	chunks, cur := []string{}, []string{}
	for i, line := range strings.Split(text, "\n") {
		if i > 0 && len(line) > 2 && strings.HasPrefix(line, "  ") && !isSpace(line[2]) {
			chunks, cur = append(chunks, strings.Join(cur, "\n")), nil
		}
		cur = append(cur, line)
	}
	chunks = append(chunks, strings.Join(cur, "\n"))
	keys, blocks := []string{}, map[string]string{}
	for _, c := range chunks {
		b := strings.Trim(c, "\n")
		if b == "" {
			continue
		}
		key := strings.SplitN(b, "\n", 2)[0]
		if _, ok := blocks[key]; !ok {
			keys = append(keys, key)
		}
		blocks[key] = b
	}
	return keys, blocks
}

func missingPnpmBlocks(project, known, section string) []string {
	_, have := pnpmBlocks(pnpmSection(project, section))
	keys, blocks := pnpmBlocks(pnpmSection(known, section))
	out := []string{}
	for _, k := range keys {
		if _, ok := have[k]; !ok {
			out = append(out, blocks[k])
		}
	}
	return out
}

func withPnpmBlocks(lock, section string, extra []string) string {
	loc := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(section) + `:\n`).FindStringIndex(lock)
	if len(extra) == 0 || loc == nil {
		return lock
	}
	return lock[:loc[0]] + section + ":\n\n" + strings.Join(extra, "\n\n") + "\n" + lock[loc[1]:]
}

// SeedPnpmLock adds the known-good packages and snapshots that <appsDir>/pnpm-lock.yaml lacks, or
// writes the whole known-good lock when the project has none.
func SeedPnpmLock(appsDir string) []string {
	file := filepath.Join(appsDir, "pnpm-lock.yaml")
	project := readIfExists(file)
	if knownPnpmLock == "" {
		return nil
	}
	if project == "" {
		_ = os.WriteFile(file, []byte(knownPnpmLock), 0o644)
		return []string{"pnpm-lock.yaml"}
	}
	seeded, added := project, []string{}
	for _, s := range pnpmSecs {
		m := missingPnpmBlocks(project, knownPnpmLock, s)
		seeded, added = withPnpmBlocks(seeded, s, m), append(added, m...)
	}
	if seeded != project {
		_ = os.WriteFile(file, []byte(seeded), 0o644)
	}
	return added
}

// SkipStoreRecheck ports SKIP_STORE_RECHECK (runners/install.ts): pnpm skips the recheck of its
// stored files (mix deps.get runs pnpm install too); the project's own pnpm settings keep it on.
const SkipStoreRecheck = "pnpm_config_verify_store_integrity=false"

// MixDepsGet ports runners/install.ts mix_deps_get: seed the locks, then mix deps.get in the
// umbrella. skipUI sets SKIP_UI_INSTALL=1 and leaves pnpm-lock.yaml alone.
func MixDepsGet(umbrella, caller string, skipUI bool) error {
	SeedMixLock(umbrella)
	env := []string{SkipStoreRecheck}
	if skipUI {
		env = append(env, "SKIP_UI_INSTALL=1")
	} else {
		SeedPnpmLock(filepath.Join(umbrella, "apps"))
	}
	o := run.Opts{Env: env, Caller: caller, Quiet: true, QuietTee: os.Stdout}
	out, err := run.Shell(umbrella, "mix deps.get", o)
	if err == nil || !needsHexDownload(out) {
		return err
	}
	return downloadDeps(umbrella, o)
}

// needsHexDownload tells whether an offline mix deps.get stopped at a package outside the bundle.
func needsHexDownload(output string) bool {
	return strings.Contains(output, "Hex is running in offline mode") && strings.Contains(output, "not cached locally")
}

// downloadDeps fetches the packages the bundle leaves out (a log stream worker's Kafka client) from
// Hex. They stay in the tool's Hex cache, so the next run is offline again.
func downloadDeps(umbrella string, o run.Opts) error {
	if page, err := progress.StartWeb("Immutable Stack packages"); err == nil && page != "" {
		fmt.Println("  progress page " + page)
	}
	o.Env, o.QuietTee = append(append([]string{}, o.Env...), "HEX_OFFLINE=0"), nil
	err := progress.Step("downloading Hex packages", func() error {
		_, err := run.Shell(umbrella, "mix deps.get", o)
		return err
	})
	progress.Complete(err)
	return err
}

// PnpmInstall ports runners/install.ts pnpm_install: seed pnpm-lock.yaml, then run the given install.
func PnpmInstall(appsDir, command string, o run.Opts) error {
	SeedPnpmLock(appsDir)
	o.Env = append(append([]string{}, o.Env...), SkipStoreRecheck)
	_, err := run.Shell(appsDir, command, o)
	return err
}
