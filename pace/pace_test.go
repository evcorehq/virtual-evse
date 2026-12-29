//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package pace_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/virtual-evse/pace"
)

const (
	fast    = 10
	tooFast = 11
	stopped = 0
	whole   = 100 * time.Second
	half    = whole / 2
)

func newClock(t *testing.T, speed int) *pace.Clock {
	t.Helper()

	clock, err := pace.New(speed)
	if err != nil {
		t.Fatal(err)
	}

	return clock
}

func setSpeed(t *testing.T, clock *pace.Clock, speed int) {
	t.Helper()

	err := clock.SetSpeed(speed)
	if err != nil {
		t.Fatal(err)
	}
}

func TestWait_speed(t *testing.T) {
	t.Parallel()

	for speed := pace.MinSpeed; speed <= pace.MaxSpeed; speed++ {
		synctest.Test(t, func(t *testing.T) { testSpeed(t, speed) })
	}
}

func testSpeed(t *testing.T, speed int) {
	t.Helper()

	began := time.Now()

	err := newClock(t, speed).Wait(t.Context(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	want := time.Minute / time.Duration(speed)
	if got := time.Since(began); got != want {
		t.Errorf("speed %d: waited %s, want %s", speed, got, want)
	}
}

func TestSetSpeed_changesARunningWait(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		clock := newClock(t, pace.MinSpeed)
		began := time.Now()
		done := make(chan time.Duration)

		go func() {
			_ = clock.Wait(t.Context(), whole) // ctx goes on

			done <- time.Since(began)
		}()

		time.Sleep(half) // 50 s are left
		setSpeed(t, clock, fast)
		time.Sleep(time.Second) // 40 s are left
		setSpeed(t, clock, pace.MinSpeed)

		const want = 91 * time.Second
		if got := <-done; got != want {
			t.Errorf("waited %s, want %s", got, want)
		}

		if clock.Speed() != pace.MinSpeed {
			t.Errorf("Speed: got %d", clock.Speed())
		}
	})
}

func TestWait_endsWithItsContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		err := newClock(t, pace.MinSpeed).Wait(ctx, time.Hour)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v, want DeadlineExceeded", err)
		}
	})
}

// A wait of no time ends with its context too.
func TestWait_noTimeLeft(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := newClock(t, pace.MinSpeed).Wait(ctx, stopped)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want Canceled", err)
	}
}

func TestSpeed_outOfRange(t *testing.T) {
	t.Parallel()

	clock := newClock(t, fast)

	for _, speed := range []int{stopped, tooFast} {
		_, err := pace.New(speed)
		if !errors.Is(err, pace.ErrInvalidSpeed) {
			t.Errorf("New(%d): got %v, want ErrInvalidSpeed", speed, err)
		}

		err = clock.SetSpeed(speed)
		if !errors.Is(err, pace.ErrInvalidSpeed) {
			t.Errorf("SetSpeed(%d): got %v, want ErrInvalidSpeed", speed, err)
		}
	}

	if clock.Speed() != fast {
		t.Errorf("a refused speed changed the clock to %d", clock.Speed())
	}
}
