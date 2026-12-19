package progress

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

//go:embed web.html
var page []byte

//go:embed logo.webp
var logo []byte

// State is one bar as the browser page sees it.
type State struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Kind  string `json:"kind"` // "download", "install", "prompt" (text question) or "tool" (icon button)
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	Text  string `json:"text"`
	Fin   bool   `json:"fin"`
	Group string `json:"group,omitempty"` // "tool": the tile grid it sits in ("optional" or "devtools")
	Icon  string `json:"icon,omitempty"`  // "tool": the tile's icon name (an SVG in web.html)
}

// hub serves the progress page from inside the binary and streams bar states to it over
// Server-Sent Events. No Node or Go toolchain is needed on the user's machine.
type hub struct {
	mu     sync.Mutex
	order  []string
	states map[string]State
	subs   map[chan []byte]struct{}
	url    string
}

var web *hub

const redrawInterval = time.Second

// Every command that downloads or installs calls StartWeb before its first download or install
// and Complete when it ends, and shows each piece of work with New (bytes), NewInstall (counted
// steps) or Step (one unit of work). Set IMM_STACK_NO_BROWSER=1 to skip the page; it is skipped
// in CI automatically.

// StartWeb starts the progress server on a free localhost port and opens it in the default
// browser. Call it before the first download or install. Returns the page URL, or "" when the
// page is turned off.
func StartWeb(title string) (string, error) {
	if os.Getenv("IMM_STACK_NO_BROWSER") != "" || os.Getenv("CI") != "" {
		return "", nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	h := &hub{states: map[string]State{}, subs: map[chan []byte]struct{}{}}
	h.url = fmt.Sprintf("http://%s/", ln.Addr())
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	mux.HandleFunc("/logo.webp", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/webp")
		w.Write(logo)
	})
	mux.HandleFunc("/title", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(title)) })
	mux.HandleFunc("/events", h.events)
	mux.HandleFunc("/answer", answer)
	go http.Serve(ln, mux)
	web = h
	return h.url, openBrowser(h.url)
}

func (h *hub) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := make(chan []byte, 64)
	h.mu.Lock()
	for _, id := range h.order {
		b, _ := json.Marshal(h.states[id])
		ch <- b
	}
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.subs, ch); h.mu.Unlock() }()
	for {
		select {
		case <-r.Context().Done():
			return
		case b := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
		}
	}
}

// Complete tells the page the whole run ended (ok or failed) and gives it a moment to receive
// the last frames before the process exits.
func Complete(err error) {
	if web == nil {
		return
	}
	text := "Done"
	if err != nil {
		text = "Failed: " + err.Error()
	}
	publish(State{ID: "_complete", Kind: "complete", Text: text, Fin: err == nil})
	time.Sleep(time.Second)
}

// Success tells the page the install finished; with no failed bar it swaps its lists for the
// success message.
func Success() { publish(State{ID: "_success", Kind: "success", Fin: true}) }

// Step shows one unit of work as an install bar that fills when fn returns.
func Step(label string, fn func() error) error {
	return StepWithNote(label, func(func(string)) error { return fn() })
}

func StepWithNote(label string, fn func(note func(string)) error) error {
	b := NewInstall(label, 1)
	b.draw()
	stopRedraw := b.redrawEvery(redrawInterval)
	err := fn(func(note string) { b.note.Store(note) })
	stopRedraw()
	if err == nil {
		b.Add(1)
	} else {
		b.label += " (failed)"
	}
	b.Finish()
	return err
}

func publish(s State) {
	h := web
	if h == nil {
		return
	}
	b, _ := json.Marshal(s)
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.states[s.ID]; !ok {
		h.order = append(h.order, s.ID)
	}
	h.states[s.ID] = s
	for ch := range h.subs {
		select {
		case ch <- b:
		default: // slow client: drop this frame, the next one carries the full state
		}
	}
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
