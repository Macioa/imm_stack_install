// Package devkit is -devkit: in place of the usual install it downloads the dev kit archive
// (the Windows installers for the apps in ImmutableStack's scripts/dev_kit.md) from the bundles
// release, then lists each app in the terminal and on the browser page, each with an install
// button. Picking one runs its installer; the user finishes it in the installer's own window.
package devkit

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/install"
	"github.com/Macioa/imm_stack_install/internal/progress"
)

// Item is one app in the archive. Args are the installer's args (none: its own setup window).
type Item struct {
	ID, Name, File string
	Args           []string
}

// Items follows scripts/dev_kit.md. tools/devkit/pack.sh builds the archive with these files.
var Items = []Item{
	{"claude", "Claude Code", "claude.exe", []string{"install"}},
	{"docker", "Docker Desktop", "DockerDesktopInstaller.exe", nil},
	{"dbeaver", "DBeaver Community", "dbeaver-ce-setup.exe", nil},
	{"postman", "Postman", "PostmanSetup.exe", nil},
	{"github", "GitHub Desktop", "GitHubDesktopSetup.exe", nil},
}

func ArchiveName() string {
	return fmt.Sprintf("imm_stack_devkit_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
}

func Dir() string { return filepath.Join(home.Downloads(), "devkit") }

func Run(args []string) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("-devkit has Windows installers only for now")
	}
	base := install.BaseURL()
	for i, a := range args {
		if a == "-url" && i+1 < len(args) {
			base = strings.TrimRight(args[i+1], "/")
		}
	}
	if page, err := progress.StartWeb("Immutable Stack dev kit"); err == nil && page != "" {
		fmt.Println("  dev kit page " + page)
	}
	err := install.Unpack(base+"/"+ArchiveName(), Dir(), "  downloading dev kit")
	if err == nil {
		pick()
	}
	progress.Complete(err)
	return err
}

// pick serves the list until every app ran or the terminal answers "q" (or closes).
func pick() {
	wg, mu, started := sync.WaitGroup{}, sync.Mutex{}, map[string]bool{}
	start := func(it Item) {
		mu.Lock()
		defer mu.Unlock()
		if started[it.ID] {
			return
		}
		started[it.ID] = true
		wg.Add(1)
		go func() { defer wg.Done(); installOne(it) }()
	}
	for _, it := range Items {
		progress.Choice("devkit_"+it.ID, it.Name, "Install")
		go func() {
			for range progress.Answers("devkit_" + it.ID) {
				start(it)
			}
		}()
	}
	fmt.Println("\nDev kit (also on the browser page):")
	for i, it := range Items {
		fmt.Printf("  %d) %s\n", i+1, it.Name)
	}
	fmt.Println("Install which? Numbers separated by commas, a for all, q when done.")
	for line := range progress.Lines() {
		switch l := strings.ToLower(line); l {
		case "q", "quit", "done":
			wg.Wait()
			return
		case "a", "all":
			for _, it := range Items {
				start(it)
			}
		default:
			for _, n := range strings.Split(l, ",") {
				if i, err := strconv.Atoi(strings.TrimSpace(n)); err == nil && i >= 1 && i <= len(Items) {
					start(Items[i-1])
				}
			}
		}
		fmt.Println("More? (numbers, a, or q when done)")
	}
	wg.Wait()
}

func installOne(it Item) {
	id := "devkit_" + it.ID
	progress.ChoiceStatus(id, it.Name, "Installing…", true)
	fmt.Println("  running " + it.Name + " installer")
	cmd := exec.Command(filepath.Join(Dir(), it.File), it.Args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Println("  " + it.Name + " installer: " + err.Error())
		progress.ChoiceStatus(id, it.Name+" (failed: "+err.Error()+")", "Retry", false)
		return
	}
	fmt.Println("  " + it.Name + " installed")
	progress.ChoiceStatus(id, it.Name, "Installed", true)
}
