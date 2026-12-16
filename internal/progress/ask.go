package progress

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
)

// Prompts and tiles are answered from the terminal or the browser page, whichever comes first.
// Ask shows a text question (a pop up on the page); Tool shows an icon tile. The page
// posts answers to /answer, and the terminal reads stdin lines through one shared reader.

var (
	answersMu sync.Mutex
	answers   = map[string]chan string{}
	stdinOnce sync.Once
	stdin     = make(chan string)
)

// Lines returns the shared stdin line channel, so prompts never compete for os.Stdin.
func Lines() <-chan string {
	stdinOnce.Do(func() {
		go func() {
			sc := bufio.NewScanner(os.Stdin)
			for sc.Scan() {
				stdin <- strings.TrimSpace(sc.Text())
			}
			close(stdin)
		}()
	})
	return stdin
}

// Answers returns the channel the page's answers for id arrive on.
func Answers(id string) chan string {
	answersMu.Lock()
	defer answersMu.Unlock()
	if answers[id] == nil {
		answers[id] = make(chan string, 8)
	}
	return answers[id]
}

func answer(w http.ResponseWriter, r *http.Request) {
	id, value := r.URL.Query().Get("id"), r.URL.Query().Get("value")
	select {
	case Answers(id) <- value:
	default:
	}
	w.WriteHeader(http.StatusNoContent)
}

// Ask prints question in the terminal and pops it up on the page, and returns the first answer
// from either ("" for skip, or when stdin closes with no page).
func Ask(id, question string) string {
	fmt.Print(question + " ")
	publish(State{ID: id, Kind: "prompt", Label: question})
	defer publish(State{ID: id, Kind: "prompt", Label: question, Fin: true})
	select {
	case v, ok := <-Lines():
		if !ok {
			return ""
		}
		return v
	case v := <-Answers(id):
		fmt.Println(v)
		return v
	}
}

// Tool shows (or updates) an icon tile in group on the page. Clicks arrive on Answers(id); a
// busy or fin tile ignores them. status is the small text under the label.
func Tool(id, group, icon, label, status string, busy, fin bool) {
	publish(State{ID: id, Kind: "tool", Group: group, Icon: icon, Label: label, Text: status, Done: map[bool]int64{true: 1}[busy], Fin: fin})
}
