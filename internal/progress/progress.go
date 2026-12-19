// Package progress draws a single-line terminal progress bar for byte streams.
package progress

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

// Bar counts bytes (downloads) or steps (installs) and redraws at most every 100ms, in the
// terminal and, when StartWeb has run, on the browser progress page.
type Bar struct {
	id    string
	label string
	kind  string
	total int64
	done  atomic.Int64
	start time.Time
	last  atomic.Int64
	out   io.Writer
	fin   atomic.Bool
	note  atomic.Value
}

var nextID atomic.Int64

// New is a download bar counting bytes.
func New(label string, total int64) *Bar { return newBar(label, "download", total) }

// NewInstall is an install bar counting steps (files, packages).
func NewInstall(label string, total int64) *Bar { return newBar(label, "install", total) }

func newBar(label, kind string, total int64) *Bar {
	b := &Bar{id: fmt.Sprint(nextID.Add(1)), label: label, kind: kind, total: total, start: time.Now(), out: os.Stderr}
	publish(b.state())
	return b
}

func (b *Bar) state() State {
	return State{ID: b.id, Label: strings.TrimSpace(b.label), Kind: b.kind, Done: b.done.Load(), Total: b.total, Text: b.text(), Fin: b.fin.Load()}
}

// Reader wraps r so every Read advances the bar.
func (b *Bar) Reader(r io.Reader) io.Reader { return &counting{r: r, bar: b} }

type counting struct {
	r   io.Reader
	bar *Bar
}

func (c *counting) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.bar.Add(int64(n))
	return n, err
}

func (b *Bar) Add(n int64) {
	b.done.Add(n)
	now := time.Now().UnixMilli()
	if now-b.last.Load() >= 100 {
		b.last.Store(now)
		b.draw()
	}
}

func (b *Bar) Finish() {
	b.fin.Store(true)
	b.draw()
	fmt.Fprintln(b.out)
}

func (b *Bar) draw() {
	fmt.Fprintf(b.out, "\r%s %s %s   ", b.label, bar(b.done.Load(), b.total), b.text())
	publish(b.state())
}

func (b *Bar) text() string {
	done := b.done.Load()
	switch {
	case b.kind == "install" && b.total == 1:
		return fmt.Sprintf("%.1fs", time.Since(b.start).Seconds()) + b.noteText()
	case b.kind == "install":
		return fmt.Sprintf("%d/%d", done, b.total)
	}
	rate := float64(done) / max(time.Since(b.start).Seconds(), 0.001)
	return sizes(done, b.total) + " " + human(int64(rate)) + "/s"
}

func (b *Bar) noteText() string {
	if note, _ := b.note.Load().(string); note != "" {
		return " · " + note
	}
	return ""
}

func (b *Bar) redrawEvery(interval time.Duration) (stop func()) {
	done, stopped := make(chan struct{}), make(chan struct{})
	ticker := time.NewTicker(interval)
	go func() {
		defer close(stopped)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				b.draw()
			case <-done:
				return
			}
		}
	}()
	return func() { close(done); <-stopped }
}

func bar(done, total int64) string {
	const width = 30
	switch {
	case total <= 0:
		return "[" + strings.Repeat("=", int(done/1_000_000)%width) + ">" + "]"
	default:
		filled := int(min(done, total) * width / total)
		return fmt.Sprintf("[%s%s] %3d%%", strings.Repeat("█", filled), strings.Repeat("░", width-filled), min(done, total)*100/total)
	}
}

func sizes(done, total int64) string {
	if total <= 0 {
		return human(done)
	}
	return human(done) + "/" + human(total)
}

func human(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2fGB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1fMB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0fKB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%dB", n)
	}
}
