//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package station_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/station"
)

const pollEvery = 5 * time.Millisecond

// resettable returns a running station whose EVerest can end by itself.
func resettable(
	t *testing.T, change func(*station.Config),
) (*station.Station, *fakeRuntime) {
	t.Helper()

	runtime := newRuntime(nil)
	cfg := testConfig(t, runtime, nil)
	cfg.Dial = func(context.Context) (station.Bus, error) {
		return newFakeBus(readyModules()...), nil
	}
	change(&cfg)

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return vevse, runtime
}

// await waits until something is true.
func await(t *testing.T, what string, isTrue func() bool) {
	t.Helper()

	end := time.Now().Add(waitLimit)
	for !isTrue() {
		if time.Now().After(end) {
			t.Fatalf("never: %s", what)
		}

		time.Sleep(pollEvery)
	}
}

func isUp(vevse *station.Station) bool {
	return !errors.Is(vevse.Unplug(evse1), station.ErrNotRunning)
}

// A Reset from the CSMS ends EVerest. A real station boots again.
func TestRestart(t *testing.T) {
	t.Parallel()

	vevse, runtime := resettable(t, func(*station.Config) {})

	messages, err := vevse.Messages(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for restarts := one; restarts <= two; restarts++ {
		runtime.exit(nil)

		await(t, "the station boots again", func() bool {
			return runtime.starts() == one+restarts && isUp(vevse)
		})
	}

	select {
	case _, open := <-messages:
		t.Errorf("Messages ended: open = %t", open)
	default:
	}

	err = vevse.Stop(t.Context())
	if err != nil {
		t.Error(err)
	}

	time.Sleep(shortWait)

	if got := runtime.starts(); got != one+two {
		t.Errorf("%d starts, want no other one after Stop", got)
	}
}

// Nobody gets the error of a restart, so Stop must still work.
func TestRestart_fails(t *testing.T) {
	t.Parallel()

	vevse, runtime := resettable(t, func(*station.Config) {})

	messages, err := vevse.Messages(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	runtime.exit(errFake)
	expectClosed(t, messages)

	if isUp(vevse) {
		t.Error("the station is up")
	}

	err = vevse.Stop(t.Context())
	if err != nil {
		t.Errorf("Stop: %v", err)
	}

	err = vevse.Stop(t.Context())
	if !errors.Is(err, station.ErrNotRunning) {
		t.Errorf("second Stop: got %v, want ErrNotRunning", err)
	}
}

func TestRestart_stopped(t *testing.T) {
	t.Parallel()

	dialling := make(chan struct{})
	dials := first

	vevse, runtime := resettable(t, func(cfg *station.Config) {
		dial := cfg.Dial
		cfg.Dial = func(ctx context.Context) (station.Bus, error) {
			dials++
			if dials == one {
				return dial(ctx)
			}

			close(dialling)
			<-ctx.Done() // the broker never answers

			return nil, ctx.Err()
		}
	})

	runtime.exit(nil)
	<-dialling

	err := vevse.Stop(t.Context())
	if err != nil {
		t.Errorf("Stop: %v", err)
	}

	if isUp(vevse) || len(runtime.stops()) != two {
		t.Errorf("got %d stops, want the station stopped twice",
			len(runtime.stops()))
	}
}
