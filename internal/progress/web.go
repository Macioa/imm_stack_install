package progress

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"sync"
)

//go:embed web.html
var page []byte

//go:embed logo.webp
var logo []byte

// State is one bar as the browser page sees it.
type State struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Kind  string `json:"kind"` // "download" or "install"
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	Text  string `json:"text"`
	Fin   bool   `json:"fin"`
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

// StartWeb starts the progress server on a free localhost port and opens it in the default
// browser. Call it before the first download or install. Returns the page URL.
func StartWeb(title string) (string, error) {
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
