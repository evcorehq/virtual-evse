//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package station_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/evcorehq/virtual-evse/station"
)

const (
	folderMode  = 0o700
	ownFileMode = 0o600
)

// uriInside returns the address of the CSMS that EVerest reads.
func uriInside(t *testing.T, dir string) string {
	t.Helper()

	data, err := os.ReadFile( //nolint:gosec // a folder of the test
		filepath.Join(dir, "ocpp16.json"))
	if err != nil {
		t.Fatal(err)
	}

	return string(regexp.MustCompile(
		`"CentralSystemURI": "ws://127\.0\.0\.1:\d+/`).Find(data))
}

func TestNetwork(t *testing.T) {
	t.Parallel()

	cfg := testConfig(t, newRuntime(nil), newFakeBus(readyModules()...))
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

	address := uriInside(t, cfg.Dir)
	if address == "" {
		t.Error("EVerest does not connect to the relay")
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

	vevse, _, _ := started(t)

	err := vevse.NetworkDown()
	if !errors.Is(err, station.ErrNoRelay) {
		t.Errorf("got %v, want ErrNoRelay", err)
	}
}

// TestNetwork_startFails checks that a relay that cannot start leaves no
// running station.
func TestNetwork_startFails(t *testing.T) {
	t.Parallel()

	cfg := testConfig(t, newRuntime(nil), newFakeBus(readyModules()...))
	cfg.Relay = true

	err := errors.Join(os.MkdirAll(cfg.Dir, folderMode), os.WriteFile(
		filepath.Join(
			cfg.Dir,
			"relay-address",
		),
		[]byte("nowhere"),
		ownFileMode,
	))
	if err != nil {
		t.Fatal(err)
	}

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err == nil {
		t.Error("starts without its relay")
	}

	err = vevse.Stop(t.Context())
	if !errors.Is(err, station.ErrNotRunning) {
		t.Errorf("got %v, want ErrNotRunning", err)
	}
}
