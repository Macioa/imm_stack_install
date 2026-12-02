// Package logx ports utils/logger.ts without the reading pauses (performance first).
package logx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var colors = map[string]string{
	"GREEN":  "\x1b[38;2;0;255;0m",
	"RED":    "\x1b[38;2;255;0;0m",
	"YELLOW": "\x1b[38;2;255;255;0m",
	"BLUE":   "\x1b[38;2;80;120;255m",
	"TEAL":   "\x1b[38;2;0;255;255m",
	"PURPLE": "\x1b[38;2;255;0;255m",
	"TAN":    "\x1b[38;2;210;180;140m",
	"PINK":   "\x1b[38;2;255;0;127m",
}

var (
	mu      sync.Mutex
	level   = 3
	logFile string
)

func SetLevel(l int) { level = l }

// SetFile streams logs to a file instead of the terminal (-quick).
func SetFile(file string) string {
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	logFile = file
	return file
}

// Log prints args at a level with an optional color name, like log({level, color}, ...).
func Log(l int, color string, args ...any) {
	if l > level {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	text := strings.TrimRight(fmt.Sprintln(args...), "\n")
	if logFile != "" {
		appendFile(logFile, text+"\n")
		return
	}
	fmt.Println(styled(l, color, text))
}

func styled(l int, color, text string) string {
	code := colors[color]
	bold := map[bool]string{true: "\x1b[1m", false: ""}[l == 1]
	if code == "" && bold == "" {
		return text
	}
	return bold + code + text + "\x1b[0m"
}

func appendFile(file, text string) {
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(text)
}

// Fatal prints the error and exits 1, like utils/exit.ts.
func Fatal(err error) {
	fmt.Fprintln(os.Stderr, colors["RED"]+err.Error()+"\x1b[0m")
	os.Exit(1)
}
