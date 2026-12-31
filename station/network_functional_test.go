//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package station_test

import (
	"errors"
	"testing"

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
