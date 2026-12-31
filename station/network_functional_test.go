//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package station_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/station"
)

func TestNetwork(t *testing.T) {
	t.Parallel()

	runtime := newRuntime(nil)
	cfg := testConfig(t, runtime, newFakeBus(readyModules()...))
	cfg.Relay = true

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.NetworkDown()
	if !errors.Is(err, station.ErrNotRunning) {
		t.Errorf("before Start: got %v, want ErrNotRunning", err)
	}

	err = vevse.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if runtime.started[first].Env["http_proxy"] == "" {
		t.Error("EVerest does not know the relay")
	}

	err = errors.Join(vevse.NetworkDown(), vevse.NetworkUp(),
		vevse.Stop(t.Context()))
	if err != nil {
		t.Error(err)
	}

	err = vevse.NetworkUp()
	if !errors.Is(err, station.ErrNotRunning) {
		t.Errorf("after Stop: got %v, want ErrNotRunning", err)
	}
}

func TestNetwork_noRelay(t *testing.T) {
	t.Parallel()

	vevse, runtime, _ := started(t)

	err := vevse.NetworkDown()
	if !errors.Is(err, station.ErrNoRelay) {
		t.Errorf("got %v, want ErrNoRelay", err)
	}

	if len(runtime.started[first].Env) != first {
		t.Errorf("EVerest got %v, want nothing", runtime.started[first].Env)
	}
}

// zero is the value of a problem that a network does not have.
const zero = 0

func TestDegradeNetwork(t *testing.T) {
	t.Parallel()

	cfg := testConfig(t, newRuntime(nil), newFakeBus(readyModules()...))
	cfg.Relay = true

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = vevse.Stop(t.Context()) }()

	slow := station.Network{
		Delay: shortWait, BytesPerSecond: maxCurrentA, BreakEvery: waitLimit,
		IsSilent: true,
	}
	good := station.Network{
		Delay: zero, BytesPerSecond: zero, BreakEvery: zero, IsSilent: false,
	}

	for _, step := range []struct {
		change func() error
		want   station.NetworkState
	}{
		{
			func() error { return vevse.DegradeNetwork(slow) },
			station.NetworkState{Network: slow, IsDown: false},
		},
		{vevse.NetworkDown, station.NetworkState{Network: good, IsDown: true}},
		{vevse.NetworkUp, station.NetworkState{Network: good, IsDown: false}},
	} {
		err = step.change()
		got, stateErr := vevse.NetworkState()

		if err != nil || stateErr != nil || got != step.want {
			t.Errorf("got %+v, %v, %v, want %+v", got, err, stateErr,
				step.want)
		}
	}
}

func TestDegradeNetwork_invalid(t *testing.T) {
	t.Parallel()

	vevse, _, _ := started(t)

	for _, delay := range []time.Duration{zero, -time.Second} {
		err := vevse.DegradeNetwork(station.Network{
			Delay: delay, BytesPerSecond: zero, BreakEvery: zero,
			IsSilent: false,
		})
		if !errors.Is(err, station.ErrInvalidNetwork) {
			t.Errorf("delay %s: got %v, want ErrInvalidNetwork", delay, err)
		}
	}

	tooFast := math.MaxInt32
	tooFast++ // negative where int has 32 bits, which is not valid either

	err := vevse.DegradeNetwork(station.Network{
		Delay: time.Second, BytesPerSecond: tooFast,
		BreakEvery: zero, IsSilent: false,
	})
	if !errors.Is(err, station.ErrInvalidNetwork) {
		t.Errorf("rate: got %v, want ErrInvalidNetwork", err)
	}
}
