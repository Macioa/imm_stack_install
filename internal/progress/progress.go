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

// Bar counts bytes as they pass through Reader and redraws at most every 100ms.
type Bar struct {
	label string
	total int64
	done  atomic.Int64
	start time.Time
	last  atomic.Int64
	out   io.Writer
}

func New(label string, total int64) *Bar {
	return &Bar{label: label, total: total, start: time.Now(), out: os.Stderr}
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
	b.draw()
	fmt.Fprintln(b.out)
}

func (b *Bar) draw() {
	done := b.done.Load()
	secs := time.Since(b.start).Seconds()
	rate := float64(done) / max(secs, 0.001)
	fmt.Fprintf(b.out, "\r%s %s %s %s/s   ", b.label, bar(done, b.total), sizes(done, b.total), human(int64(rate)))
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
