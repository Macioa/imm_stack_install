// Package tools is the optional step at the end of a successful -install. The terminal asks
// whether to install the tools for mobile development and whether to open the dev kit; the
// progress page shows the same choices as tiles: Tools for mobile development, Dev tools (it
// downloads the dev kit, then shows a tile per app, each installing on its own) and Clean up.
// Either side can start each one; the process ends when the terminal is done and every started
// job finished.
//
//	tools.Offer(install.BaseURL())
package tools

import (
	"fmt"
	"runtime"
	"strings"
	"sync"

	"github.com/Macioa/imm_stack_install/internal/cleanup"
	"github.com/Macioa/imm_stack_install/internal/devkit"
	"github.com/Macioa/imm_stack_install/internal/mobilekit"
	"github.com/Macioa/imm_stack_install/internal/progress"
)

const (
	mobileID  = "tools_mobile"
	devID     = "tools_devkit"
	cleanID   = "tools_cleanup"
	group     = "optional"
	mobileLbl = "Tools for mobile development"
	devLbl    = "Dev tools"
	cleanLbl  = "Clean up"
)

// Offer shows the tiles, asks in the terminal, and returns once both sides are done.
func Offer(base string) {
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		running = map[string]bool{}
		kit     *devkit.Picker
	)
	// once runs job for id unless it is already running; done reports whether it succeeded.
	once := func(id string, job func() bool) bool {
		mu.Lock()
		if running[id] {
			mu.Unlock()
			return false
		}
		running[id] = true
		wg.Add(1)
		mu.Unlock()
		defer func() { mu.Lock(); running[id] = false; mu.Unlock(); wg.Done() }()
		return job()
	}
	mobile := func() bool {
		progress.Tool(mobileID, group, "📱", mobileLbl, "Installing…", true, false)
		if err := mobilekit.Install(base); err != nil {
			fmt.Println("  mobile tools: " + err.Error())
			progress.Tool(mobileID, group, "📱", mobileLbl, "Failed: "+err.Error()+" (click to retry)", false, false)
			return false
		}
		progress.Tool(mobileID, group, "📱", mobileLbl, "Installed", false, true)
		return true
	}
	dev := func() bool {
		mu.Lock()
		ready := kit != nil
		mu.Unlock()
		if ready {
			return true
		}
		progress.Tool(devID, group, "🧰", devLbl, "Downloading…", true, false)
		if err := devkit.Download(base); err != nil {
			fmt.Println("  dev kit: " + err.Error())
			progress.Tool(devID, group, "🧰", devLbl, "Failed: "+err.Error()+" (click to retry)", false, false)
			return false
		}
		mu.Lock()
		kit = devkit.Offer()
		mu.Unlock()
		progress.Tool(devID, group, "🧰", devLbl, "Pick a tool below", false, true)
		return true
	}
	clean := func() bool {
		progress.Tool(cleanID, group, "🧹", cleanLbl, "Cleaning…", true, false)
		msg, err := cleanup.Run()
		if err != nil {
			msg = "Failed: " + err.Error()
		}
		progress.Tool(cleanID, group, "🧹", cleanLbl, msg+" (click to run again)", false, false)
		return err == nil
	}
	progress.Tool(mobileID, group, "📱", mobileLbl, "Install", false, false)
	listen(mobileID, func() { once(mobileID, mobile) })
	if runtime.GOOS == "windows" {
		progress.Tool(devID, group, "🧰", devLbl, "Download", false, false)
		listen(devID, func() { once(devID, dev) })
	}
	progress.Tool(cleanID, group, "🧹", cleanLbl, "Remove downloads", false, false)
	listen(cleanID, func() { once(cleanID, clean) })

	fmt.Println("\nOptional (also on the browser page):")
	if yes("Install tools for mobile development?") {
		once(mobileID, mobile)
	}
	if runtime.GOOS == "windows" && yes("Download the dev kit and pick dev tools to install?") && once(devID, dev) {
		mu.Lock()
		k := kit
		mu.Unlock()
		k.Prompt()
	}
	wg.Wait()
	mu.Lock()
	k := kit
	mu.Unlock()
	if k != nil {
		k.Wait()
	}
}

func listen(id string, fn func()) {
	go func() {
		for range progress.Answers(id) {
			go fn()
		}
	}()
}

// yes asks in the terminal; Enter, "n" or a closed stdin is no.
func yes(question string) bool {
	fmt.Print(question + " [y/N] ")
	line, ok := <-progress.Lines()
	if !ok {
		fmt.Println()
	}
	return ok && strings.HasPrefix(strings.ToLower(line), "y")
}
