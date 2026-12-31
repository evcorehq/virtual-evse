//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package script_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/fault"
	"github.com/evcorehq/virtual-evse/pace"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/station"
)

const (
	first    = 0
	evse1    = 1
	evse2    = 2
	ownCard  = "EC000001"
	fast     = 10
	doPlugIn = "plug-in"
	doReboot = "reboot"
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

func (f *fakeStation) PlugIn(evse int) error { return f.at(evse, doPlugIn) }
func (f *fakeStation) Unplug(evse int) error { return f.at(evse, "unplug") }
func (f *fakeStation) Pause(evse int) error  { return f.at(evse, doPause) }
func (f *fakeStation) Resume(evse int) error { return f.at(evse, doResume) }

func (f *fakeStation) CarFault(evse int) error {
	return f.at(evse, "car-fault")
}

func (f *fakeStation) RaiseFault(evse int, kind fault.Fault) error {
	return f.at(evse, "fault "+string(kind))
}

func (f *fakeStation) ClearFault(evse int, kind fault.Fault) error {
	return f.at(evse, "clear-fault "+string(kind))
}

func (f *fakeStation) DegradeNetwork(network station.Network) error {
	return f.do(fmt.Sprintf("network-degrade %s", network.Delay))
}

func (f *fakeStation) NetworkDown() error { return f.do("network-down") }
func (f *fakeStation) NetworkUp() error   { return f.do("network-up") }

func (f *fakeStation) SetDemand(evse int, demand carsim.Demand) error {
	return f.at(evse, fmt.Sprintf("demand %v %d", demand.CurrentA,
		demand.Phases))
}

func (f *fakeStation) PresentToken(evse int, token station.Token) error {
	text := "token " + token.Value
	if token.Type != station.TokenISO14443 {
		text += " " + token.Type
	}

	return f.at(evse, text)
}

// Reboot takes a second.
func (f *fakeStation) Reboot(ctx context.Context) error {
	f.endStreams()

	select {
	case <-time.After(time.Second):
		return f.do(doReboot)
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck // a fake
	}
}

func (f *fakeStation) Events(context.Context) (<-chan station.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	stream := make(chan station.Event)
	f.streams = append(f.streams, stream)

	return stream, nil
}

// endStreams ends the events, as a stopped station does.
func (f *fakeStation) endStreams() {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, stream := range f.streams {
		close(stream)
	}

	f.streams = nil
}

func parseScript(t *testing.T, text string) script.Script {
	t.Helper()

	steps, err := script.Parse(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}

	return steps
}

// at records an action at an EVSE. EVSE 1 is not named.
func (f *fakeStation) at(evse int, action string) error {
	if evse != evse1 {
		action = fmt.Sprintf("%s at %d", action, evse)
	}

	return f.do(action)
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

	return runAt(t, evse1, fake, speed, card, text)
}

func runAt(
	t *testing.T,
	evse int,
	fake *fakeStation,
	speed int,
	card, text string,
) error {
	t.Helper()

	return runWith(t.Context(), t, evse, fake, speed, card, text)
}

func runWith(
	ctx context.Context,
	t *testing.T,
	evse int,
	fake *fakeStation,
	speed int,
	card, text string,
) error {
	t.Helper()

	clock, err := pace.New(speed)
	if err != nil {
		t.Fatal(err)
	}

	defer fake.endStreams()

	//nolint:wrapcheck // the test reads the error
	return parseScript(t, text).Run(ctx, script.Config{
		Station: fake, EVSE: evse, Card: card, Clock: clock,
		Before: func(script.Step) {},
	})
}

func TestRun_actionsInOrder(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		began := time.Now()

		err := run(t, fake, fast, ownCard, "plug-in\nwait 9m\ntoken\n"+
			"token OTHER MacAddress\ndemand 6 1\npause\nresume\n"+
			"car-fault\nwait 1m\nnetwork-down\nnetwork-up\nreboot\nunplug")
		if err != nil {
			t.Fatal(err)
		}

		want := []string{
			doPlugIn, "token " + ownCard, "token OTHER MacAddress",
			"demand 6 1", doPause, doResume, "car-fault",
			"network-down", "network-up", doReboot, "unplug",
		}
		if !slices.Equal(fake.did, want) {
			t.Errorf(gotWant, fake.did, want)
		}

		const want10 = time.Minute + time.Second // with the reboot
		if got := time.Since(began); got != want10 {
			t.Errorf("10 minutes at speed 10 took %s, want %s", got, want10)
		}
	})
}

func TestRun_onAnotherEVSE(t *testing.T) {
	t.Parallel()

	fake := newFake()

	err := runAt(t, evse2, fake, evse1, ownCard, "plug-in\ntoken A\n"+
		"demand 6 1\npause\nresume\ncar-fault\nunplug")
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"plug-in at 2", "token A at 2", "demand 6 1 at 2", "pause at 2",
		"resume at 2", "car-fault at 2", "unplug at 2",
	}
	if !slices.Equal(fake.did, want) {
		t.Errorf(gotWant, fake.did, want)
	}
}

// A step that did not come from a script has no line.
func TestRun_stepWithoutALine(t *testing.T) {
	t.Parallel()

	step, err := script.ParseStep(doPause)
	if err != nil {
		t.Fatal(err)
	}

	fake := newFake()
	fake.fail = doPause

	defer fake.endStreams()

	clock, err := pace.New(evse1)
	if err != nil {
		t.Fatal(err)
	}

	err = script.Script{step}.Run(t.Context(), script.Config{
		Station: fake, EVSE: evse1, Card: ownCard, Clock: clock,
		Before: func(script.Step) {},
	})
	if err == nil || err.Error() != "pause: fake" {
		t.Errorf("got %v, want pause: fake", err)
	}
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

// A cancelled run ends in the step that waits, and does no other step.
func TestRun_cancelled(t *testing.T) {
	t.Parallel()

	for _, step := range []string{
		"wait 1h", "wait-for ChargingStarted 1h", doReboot,
	} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) { cancelDuring(t, step) })
		})
	}
}

func cancelDuring(t *testing.T, step string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()

	fake := newFake()

	err := runWith(ctx, t, evse1, fake, evse1, ownCard, step+"\nplug-in")
	if !errors.Is(err, context.DeadlineExceeded) || len(fake.did) > first {
		t.Errorf("got %v after %q", err, fake.did)
	}
}

// A run that ends while Before tells about a step does not do that step.
func TestRun_cancelledBetweenSteps(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	clock, err := pace.New(evse1)
	if err != nil {
		t.Fatal(err)
	}

	fake := newFake()
	defer fake.endStreams()

	err = parseScript(t, "plug-in\npause").Run(ctx, script.Config{
		Station: fake, EVSE: evse1, Card: ownCard, Clock: clock,
		Before: func(step script.Step) {
			if step.Action == script.Pause {
				cancel()
			}
		},
	})
	if !errors.Is(err, context.Canceled) ||
		!strings.HasPrefix(err.Error(), "line 2: pause") {
		t.Errorf("got %v, want Canceled on line 2", err)
	}

	if want := []string{doPlugIn}; !slices.Equal(fake.did, want) {
		t.Errorf(gotWant, fake.did, want)
	}
}

// The station stops during a script. An event that came before still counts.
func TestRun_waitForAfterTheLastEvent(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		began := time.Now()

		go func() {
			fake.send(evse1, station.Authorized)
			fake.endStreams()
		}()

		err := run(t, fake, evse1, ownCard,
			"wait-for Authorized 1h\nwait-for ChargingStarted 1h")
		if !errors.Is(err, script.ErrEventsEnded) ||
			!strings.HasPrefix(err.Error(), "line 2") {
			t.Errorf("got %v, want ErrEventsEnded on line 2", err)
		}

		if got := time.Since(began); got != time.Second {
			t.Errorf("the script took %s, want 1s", got)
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
