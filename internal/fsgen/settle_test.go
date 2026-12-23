package fsgen

import (
	"errors"
	"testing"
)

// A format that fails while background work relinks node_modules waits for it and runs once more.
func TestSettledRetriesAfterBackgroundWork(t *testing.T) {
	waited, runs := 0, 0
	WaitFor(func() { waited++ })
	defer WaitFor(nil)
	err := settled(func() error {
		runs++
		if waited == 0 {
			return errors.New(`Command "oxfmt" not found`)
		}
		return nil
	})
	if err != nil || waited != 1 || runs != 2 {
		t.Errorf("err %v, waited %d, runs %d; want nil, 1, 2", err, waited, runs)
	}
}

func TestSettledRunsOnceWithoutBackgroundWorkOrFailure(t *testing.T) {
	runs := 0
	failing := func() error { runs++; return errors.New("boom") }
	if err := settled(failing); err == nil || runs != 1 {
		t.Errorf("no background work: err %v, runs %d; want an error after 1 run", err, runs)
	}
	waited := 0
	WaitFor(func() { waited++ })
	defer WaitFor(nil)
	if err := settled(func() error { return nil }); err != nil || waited != 0 {
		t.Errorf("success: err %v, waited %d; want nil, 0", err, waited)
	}
}
