package progress

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func framesOf(t *testing.T, step func() error) []State {
	t.Helper()
	previous := web
	frames := make(chan []byte, 64)
	web = &hub{states: map[string]State{}, subs: map[chan []byte]struct{}{frames: {}}}
	defer func() { web = previous }()
	_ = step()
	close(frames)
	states := []State{}
	for raw := range frames {
		s := State{}
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatal(err)
		}
		states = append(states, s)
	}
	return states
}

func TestStepSendsElapsedTimeAndNoteWhileRunning(t *testing.T) {
	states := framesOf(t, func() error {
		return StepWithNote("  priming", func(note func(string)) error {
			note("12 packages")
			time.Sleep(redrawInterval + redrawInterval/2)
			return nil
		})
	})
	for _, s := range states {
		if !s.Fin && s.Done == 0 && strings.HasPrefix(s.Text, "1.") && strings.HasSuffix(s.Text, "12 packages") {
			return
		}
	}
	t.Fatalf("no running frame showed the time and note: %+v", states)
}

func TestFailedStepIsMarkedFailed(t *testing.T) {
	states := framesOf(t, func() error {
		return Step("  priming", func() error { return errors.New("no") })
	})
	last := states[len(states)-1]
	if !last.Fin || last.Done != 0 || last.Label != "priming (failed)" {
		t.Fatalf("%+v", last)
	}
}
