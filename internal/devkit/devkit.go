// Package devkit is -devkit. It never runs the main install. It downloads the whole dev kit
// archive (the Windows installers for the apps in ImmutableStack's scripts/dev_kit.md) from the
// bundles release at once, then lists each app in the terminal and on the browser page with its
// own install tile. Each install runs on its own, only when picked; the user finishes it in the
// installer's own window. "Delete downloads" (d, the page tile, or -devkit -delete) removes the
// downloaded installers. Versions are recorded in versions/devkit.json.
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
// Source is where tools/devkit/pack.sh downloads it.
type Item struct {
	ID, Name, File, Source string
	Args                   []string
}

// Items follows scripts/dev_kit.md. tools/devkit/pack.sh builds the archive with these files.
var Items = []Item{
	{"claude", "Claude Code (CLI)", "claude.exe", "https://downloads.claude.ai/claude-code-releases/<latest>/win32-x64/claude.exe", []string{"install"}},
	{"claude_desktop", "Claude Desktop", "ClaudeSetup.exe", "https://downloads.claude.ai/releases/win32/x64/18.19841.1/Claude-8de9990d09702d40816f7eba4cbf8cdb52d52f5b.exe", nil},
	{"docker", "Docker Desktop", "DockerDesktopInstaller.exe", "https://desktop.docker.com/win/main/amd64/Docker%20Desktop%20Installer.exe", nil},
	{"dbeaver", "DBeaver Community", "dbeaver-ce-setup.exe", "https://dbeaver.io/files/dbeaver-ce-latest-x86_64-setup.exe", nil},
	{"postman", "Postman", "PostmanSetup.exe", "https://dl.pstmn.io/download/latest/win64", nil},
	{"github", "GitHub Desktop", "GitHubDesktopSetup.exe", "https://central.github.com/deployments/desktop/desktop/latest/win32", nil},
}

const deleteID = "devkit__delete"

// icons are the page tiles' icon names (SVGs in progress/web.html), by Item ID.
var icons = map[string]string{"claude": "terminal", "claude_desktop": "monitor", "docker": "box", "dbeaver": "database", "postman": "send", "github": "branch"}

func ArchiveName() string {
	return fmt.Sprintf("imm_stack_devkit_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
}

func Dir() string { return filepath.Join(home.Downloads(), "devkit") }

func Run(args []string) error {
	base := install.BaseURL()
	for i, a := range args {
		switch {
		case a == "-delete":
			return Delete()
		case a == "-url" && i+1 < len(args):
			base = strings.TrimRight(args[i+1], "/")
		}
	}
	if runtime.GOOS != "windows" {
		return fmt.Errorf("-devkit has Windows installers only for now")
	}
	if page, err := progress.StartWeb("Immutable Stack dev kit"); err == nil && page != "" {
		fmt.Println("  dev kit page " + page)
	}
	err := Download(base)
	if err == nil {
		Offer().Prompt()
	}
	progress.Complete(err)
	return err
}

// Download fetches the whole dev kit archive, unless the one on disk is current.
func Download(base string) error {
	src := base + "/" + ArchiveName()
	if install.Current(src, Dir()) {
		fmt.Println("  dev kit already downloaded and current")
		return nil
	}
	return install.Unpack(src, Dir(), "  downloading dev kit")
}

// Delete removes the downloaded installers (installed apps stay installed).
func Delete() error {
	if err := os.RemoveAll(Dir()); err != nil {
		return err
	}
	fmt.Println("  deleted dev kit downloads in " + Dir())
	return nil
}

// Picker tracks which installs started; deleted stops new ones once the downloads are gone.
type Picker struct {
	mu      sync.Mutex
	wg      sync.WaitGroup
	started map[string]bool
	deleted bool
}

func (p *Picker) start(it Item) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.started[it.ID] || p.deleted {
		return
	}
	p.started[it.ID] = true
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		if !installOne(it) {
			p.mu.Lock()
			p.started[it.ID] = false // Retry
			p.mu.Unlock()
		}
	}()
}

// remove waits for running installers, then deletes the downloads and greys out the rest.
func (p *Picker) remove() {
	p.mu.Lock()
	p.deleted = true
	p.mu.Unlock()
	p.wg.Wait()
	if err := Delete(); err != nil {
		fmt.Println("  delete failed: " + err.Error())
		return
	}
	p.Gone()
}

// Gone stops new installs and greys out the tiles once the downloads were removed (here or by
// clean up).
func (p *Picker) Gone() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.deleted = true
	progress.Tool(deleteID, "devtools", "trash", "Delete downloads", "Deleted", false, true)
	for _, it := range Items {
		if !p.started[it.ID] {
			progress.Tool("devkit_"+it.ID, "devtools", icons[it.ID], it.Name, "Download deleted", false, true)
		}
	}
}

// Offer shows every app as a tile on the page (each click installs that one) and a delete tile.
func Offer() *Picker {
	p := &Picker{started: map[string]bool{}}
	for _, it := range Items {
		progress.Tool("devkit_"+it.ID, "devtools", icons[it.ID], it.Name, "Install", false, false)
		go func() {
			for range progress.Answers("devkit_" + it.ID) {
				p.start(it)
			}
		}()
	}
	progress.Tool(deleteID, "devtools", "trash", "Delete downloads", "Delete", false, false)
	go func() {
		for range progress.Answers(deleteID) {
			p.remove()
		}
	}()
	return p
}

// Reset shows every app as installable again after a new download (the listeners from Offer stay).
func (p *Picker) Reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.deleted, p.started = false, map[string]bool{}
	for _, it := range Items {
		progress.Tool("devkit_"+it.ID, "devtools", icons[it.ID], it.Name, "Install", false, false)
	}
	progress.Tool(deleteID, "devtools", "trash", "Delete downloads", "Delete", false, false)
}

// Wait returns once every started installer has finished.
func (p *Picker) Wait() { p.wg.Wait() }

// Prompt serves the list in the terminal until it answers "q" (or stdin closes).
func (p *Picker) Prompt() {
	fmt.Println("\nDev kit (also on the browser page):")
	for i, it := range Items {
		fmt.Printf("  %d) %s\n", i+1, it.Name)
	}
	fmt.Println("Install which? Numbers separated by commas, a for all, d to delete the downloads, q when done.")
	for line := range progress.Lines() {
		switch l := strings.ToLower(line); l {
		case "q", "quit", "done":
			p.wg.Wait()
			return
		case "d", "delete":
			p.remove()
		case "a", "all":
			for _, it := range Items {
				p.start(it)
			}
		default:
			for _, n := range strings.Split(l, ",") {
				if i, err := strconv.Atoi(strings.TrimSpace(n)); err == nil && i >= 1 && i <= len(Items) {
					p.start(Items[i-1])
				}
			}
		}
		fmt.Println("More? (numbers, a, d, or q when done)")
	}
	p.wg.Wait()
}

func installOne(it Item) bool {
	id := "devkit_" + it.ID
	progress.Tool(id, "devtools", icons[it.ID], it.Name, "Installing…", true, false)
	fmt.Println("  running " + it.Name + " installer")
	cmd := exec.Command(filepath.Join(Dir(), it.File), it.Args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Println("  " + it.Name + " installer: " + err.Error())
		progress.Tool(id, "devtools", icons[it.ID], it.Name, "Failed: "+err.Error()+" (click to retry)", false, false)
		return false
	}
	fmt.Println("  " + it.Name + " installed")
	progress.Tool(id, "devtools", icons[it.ID], it.Name, "Installed", false, true)
	return true
}
