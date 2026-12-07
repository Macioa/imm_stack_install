// Command progressdemo shows the CLI and browser progress bars with fake delays. It downloads
// and installs nothing.
//
//	go run ./tools/progressdemo
package main

import (
	"fmt"
	"time"

	"github.com/Macioa/imm_stack_install/internal/progress"
)

type fake struct {
	label string
	total int64
	steps int
}

func main() {
	url, err := progress.StartWeb("Immutable Stack install (demo)")
	if err != nil {
		fmt.Println("browser page unavailable:", err)
	} else {
		fmt.Println("Progress page:", url)
	}
	time.Sleep(1500 * time.Millisecond) // let the browser connect before anything starts

	downloads := []fake{
		{"  imm_stack_install binary", 8 << 20, 40},
		{"  toolchain bundle", 620 << 20, 160},
		{"  mobile bundle", 240 << 20, 80},
	}
	installs := []fake{
		{"  Erlang/OTP", 1200, 60},
		{"  Elixir", 400, 30},
		{"  Node + pnpm", 300, 30},
		{"  hex/mix deps", 180, 50},
		{"  pnpm store", 2400, 80},
	}
	fmt.Println("Downloading")
	for _, d := range downloads {
		run(progress.New(d.label, d.total), d)
	}
	fmt.Println("Installing")
	for _, d := range installs {
		run(progress.NewInstall(d.label, d.total), d)
	}
	fmt.Println("Done. The page stays up for 10s.")
	time.Sleep(10 * time.Second)
}

func run(b *progress.Bar, f fake) {
	chunk := f.total / int64(f.steps)
	for i := 0; i < f.steps; i++ {
		time.Sleep(40 * time.Millisecond)
		b.Add(min(chunk, f.total-chunk*int64(i)))
	}
	b.Add(f.total - chunk*int64(f.steps))
	b.Finish()
}
