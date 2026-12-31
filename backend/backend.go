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

// ErrNoLink is the error [Process.Start] wraps when it cannot make the network
// link between a DC charger and its car. It needs Linux with IPv6, the program
// ip, and the right to change the network: CAP_NET_ADMIN.
var ErrNoLink = errors.New("no link between charger and car")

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
	// Links names the network links to make before EVerest starts: one
	// for each EVSE of a DC charger, on which it talks to its car ([Process]).
	Links []string
	// OnExit, if not nil, is called once when EVerest ends without a Stop. It
	// does so after a Reset from the CSMS, because the service manager of a
	// real station starts it again. It runs in a goroutine of its own. The
	// station still needs a Stop.
	OnExit func()
}

// Runtime starts and stops stations. ADR 0005 names it the runtime
// interface; [Process] is its backend.
type Runtime interface {
	// Start starts the station and returns once it runs.
	Start(ctx context.Context, station Station) error
	// Stop stops the named station and removes what Start created.
	Stop(ctx context.Context, name string) error
}
