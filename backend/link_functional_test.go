//go:build linux && !unit && !integration

// SPDX-License-Identifier: MIT

package backend_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/evcorehq/virtual-evse/backend"
)

const scriptMode = 0o755

// fakeIP puts a program ip on PATH.
func fakeIP(t *testing.T, script string) {
	t.Helper()

	dir := t.TempDir()

	err := os.WriteFile(filepath.Join(dir, "ip"),
		[]byte("#!/bin/sh\n"+script), scriptMode)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

// startDC starts a station with one link and returns the error.
func startDC(t *testing.T, link string) error {
	t.Helper()

	fake := fakePrefix(t)
	process := &backend.Process{Prefix: fake.prefix, Broker: fake.broker}

	err := process.Start(t.Context(), backend.Station{
		Name: stationName, ConfigDir: t.TempDir(), Env: nil, OnExit: nil,
		Links: []string{link},
	})
	if err == nil {
		err = process.Stop(t.Context(), stationName)
	}

	return err //nolint:wrapcheck // the test looks at it
}

// Without the right to change the network, a DC charger does not start.
//
//nolint:paralleltest // the broker has one address, and PATH changes
func TestProcess_noLink(t *testing.T) {
	fakeIP(t, "echo 'Operation not permitted' >&2; exit 2\n")

	err := startDC(t, "vevse-none1")
	if !errors.Is(err, backend.ErrNoLink) {
		t.Errorf("got %v, want ErrNoLink", err)
	}
}

// A link of the start before is still there, but it has to be ready too.
//
//nolint:paralleltest // see above
func TestProcess_linkExists(t *testing.T) {
	fakeIP(t, "echo \"cannot $2\" >&2; exit 2\n")

	err := startDC(t, "lo")
	if !errors.Is(err, backend.ErrNoLink) ||
		!strings.Contains(err.Error(), "cannot set") {
		t.Errorf("got %v, want ErrNoLink of ip link set", err)
	}
}
