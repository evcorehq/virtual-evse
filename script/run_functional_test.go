//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package script_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/pace"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/station"
)

const (
	evse1    = 1
	evse2    = 2
	ownCard  = "EC000001"
	fast     = 10
	doPlugIn = "plug-in"
	doPause  = "pause"
	doResume = "resume"
	gotWant  = "got %q, want %q"
)

var errFake = errors.New("fake")

// fakeStation records the actions, and sends the events that a test adds.
type fakeStation struct {
	mu      sync.Mutex
	did     []string
	fail    string
	streams []chan station.Event
}

func newFake() *fakeStation {
	return &fakeStation{mu: sync.Mutex{}, did: nil, fail: "", streams: nil}
}

func (f *fakeStation) PlugIn(int) error   { return f.do(doPlugIn) }
func (f *fakeStation) Unplug(int) error   { return f.do("unplug") }
func (f *fakeStation) Pause(int) error    { return f.do(doPause) }
func (f *fakeStation) Resume(int) error   { return f.do(doResume) }
func (f *fakeStation) CarFault(int) error { return f.do("car-fault") }

func (f *fakeStation) NetworkDown() error { return f.do("network-down") }
func (f *fakeStation) NetworkUp() error   { return f.do("network-up") }

func (f *fakeStation) SetDemand(int, carsim.Demand) error {
	return f.do("demand")
}

func (f *fakeStation) PresentToken(_ int, token station.Token) error {
	return f.do("token " + token.Value)
}

func (f *fakeStation) Reboot(context.Context) error {
	f.mu.Lock()
	for _, stream := range f.streams {
		close(stream)
	}

	f.streams = nil
	f.mu.Unlock()

	return f.do("reboot")
}

func (f *fakeStation) Events(context.Context) (<-chan station.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	stream := make(chan station.Event)
	f.streams = append(f.streams, stream)

	return stream, nil
}

func parseScript(t *testing.T, text string) script.Script {
	t.Helper()

	steps, err := script.Parse(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}

	return steps
}

func (f *fakeStation) do(action string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.did = append(f.did, action)

	if action == f.fail {
		return errFake
	}

	return nil
}

// send sends an event after a pause, once the script listens.
func (f *fakeStation) send(evse int, name station.EventName) {
	time.Sleep(time.Second)
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, stream := range f.streams {
		stream <- station.Event{
			EVSE: evse, Name: name, SessionID: "", Time: time.Time{},
		}
	}
}

func run(
	t *testing.T,
	fake *fakeStation,
	speed int,
	card, text string,
) error {
	t.Helper()

	clock, err := pace.New(speed)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { // the fake ends its streams, as a stopped station does
		fake.mu.Lock()
		defer fake.mu.Unlock()

		for _, stream := range fake.streams {
			close(stream)
		}
	}()

	//nolint:wrapcheck // the test reads the error
	return parseScript(t, text).Run(t.Context(), script.Config{
		Station: fake, EVSE: evse1, Card: card, Clock: clock,
		Before: func(script.Step) {},
	})
}

func TestRun_actionsInOrder(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		began := time.Now()

		err := run(t, fake, fast, ownCard, "plug-in\nwait 9m\ntoken\n"+
			"token OTHER\ndemand 6 1\npause\nresume\ncar-fault\nwait 1m\n"+
			"reboot\nunplug")
		if err != nil {
			t.Fatal(err)
		}

		want := []string{
			doPlugIn, "token " + ownCard, "token OTHER", "demand", doPause,
			doResume, "car-fault", "reboot", "unplug",
		}
		if !slices.Equal(fake.did, want) {
			t.Errorf(gotWant, fake.did, want)
		}

		if got := time.Since(began); got != time.Minute {
			t.Errorf("10 minutes at speed 10 took %s, want 1m", got)
		}
	})
}

func TestRun_waitForTakesEventsInOrder(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()

		go func() {
			fake.send(evse2, station.SessionFinished) // another EVSE
			fake.send(evse1, station.Authorized)
			fake.send(evse1, station.ChargingStarted)
		}()

		// Both events come during the wait. The second wait-for needs an
		// Authorized after ChargingStarted, and there is none.
		err := run(t, fake, evse1, ownCard, "wait 10s\n"+
			"wait-for ChargingStarted 1s\nwait-for Authorized 1s")
		if !errors.Is(err, script.ErrNoEvent) ||
			!strings.Contains(err.Error(), "line 3") {
			t.Errorf("got %v, want ErrNoEvent on line 3", err)
		}
	})
}

func TestRun_waitForAfterAReboot(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()

		go func() {
			time.Sleep(time.Minute)
			fake.send(evse1, station.ChargingStarted)
		}()

		err := run(t, fake, evse1, ownCard,
			"reboot\nwait-for ChargingStarted 2m")
		if err != nil {
			t.Error(err)
		}
	})
}

func TestRun_stopsAtTheFirstFailure(t *testing.T) {
	t.Parallel()

	fake := newFake()
	fake.fail = doPause

	err := run(t, fake, evse1, ownCard, "plug-in\npause\nunplug")
	if !errors.Is(err, errFake) || !strings.HasPrefix(err.Error(), "line 2") {
		t.Errorf("got %v, want errFake on line 2", err)
	}

	if want := []string{doPlugIn, doPause}; !slices.Equal(fake.did, want) {
		t.Errorf(gotWant, fake.did, want)
	}
}

func TestRun_tokenWithoutACard(t *testing.T) {
	t.Parallel()

	err := run(t, newFake(), evse1, "", "token")
	if !errors.Is(err, script.ErrNoCard) {
		t.Errorf("got %v, want ErrNoCard", err)
	}
}
