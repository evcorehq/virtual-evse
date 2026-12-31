// SPDX-License-Identifier: MIT

package backend

import (
	"context"
	"errors"
)

// ErrInvalidStation is the error that [Process.Start] wraps when the station
// misses a required field.
var ErrInvalidStation = errors.New("invalid station")

// ErrStationExists is the error [Process.Start] wraps when a station runs
// already: the process backend runs one station at a time.
var ErrStationExists = errors.New("a station runs already")

// ErrBrokerInUse is the error [Process.Start] wraps when another program
// already serves [BrokerAddress], or when the started broker exits.
var ErrBrokerInUse = errors.New("broker address in use")

// ErrNoStation is the error [Process.Stop] wraps for an unknown name.
var ErrNoStation = errors.New("no such station")

// Station is what a backend needs to run one station.
type Station struct {
	// Name names the station in Stop and in errors.
	Name string
	// ConfigDir is the folder that holds the rendered files. It must be
	// writable, because EVerest keeps the station's OCPP databases there
	// (render.Render).
	ConfigDir string
	// Env holds extra environment variables for EVerest.
	Env map[string]string
}

// Runtime starts and stops stations. ADR 0005 names it the runtime
// interface; [Process] is its backend.
type Runtime interface {
	// Start starts the station and returns once it runs. The channel closes
	// when EVerest ends, by Stop or by itself: that is how EVerest does a
	// Reset from the CSMS. Stop then still removes the rest.
	Start(ctx context.Context, station Station) (<-chan struct{}, error)
	// Stop stops the named station and removes what Start created.
	Stop(ctx context.Context, name string) error
}
