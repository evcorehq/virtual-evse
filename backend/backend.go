// SPDX-License-Identifier: MIT

package backend

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strings"
)

// ErrInvalidStation is the error that [Docker.Start] wraps when the station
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
	// Name names the station's container or process group. It must be
	// unique on the host.
	Name string
	// Image is the virtual-evse image, for example
	// "ghcr.io/evcorehq/virtual-evse:2026.10.0".
	Image string
	// ConfigDir is the host folder that holds the rendered files. The
	// backend mounts it at /etc/vevse, writable, because EVerest keeps the
	// station's OCPP databases there (render.Render).
	ConfigDir string
	// Env holds extra environment variables for EVerest.
	Env map[string]string
}

// Runtime starts and stops stations. ADR 0005 names it the runtime
// interface; [Docker] is one of its backends.
type Runtime interface {
	// Start starts the station and returns once it runs.
	Start(ctx context.Context, station Station) error
	// Stop stops the named station and removes what Start created.
	Stop(ctx context.Context, name string) error
}

// Runner runs a command and returns its error. [Docker] uses it to call the
// docker CLI.
type Runner func(ctx context.Context, name string, args ...string) error

// Docker is the docker backend: one container per station.
type Docker struct {
	// Run runs the docker CLI. Nil means os/exec.
	Run Runner
}

var _ Runtime = Docker{Run: nil}

// ConfigMount is where the container sees Station.ConfigDir.
const ConfigMount = "/etc/vevse"

// Start runs "docker run" for the station.
func (d Docker) Start(ctx context.Context, station Station) error {
	args, err := RunArgs(station)
	if err != nil {
		return err
	}

	err = d.runner()(ctx, "docker", args...)
	if err != nil {
		return fmt.Errorf("start station %s: %w", station.Name, err)
	}

	return nil
}

// Stop runs "docker rm --force" for the station.
func (d Docker) Stop(ctx context.Context, name string) error {
	err := d.runner()(ctx, "docker", "rm", "--force", name)
	if err != nil {
		return fmt.Errorf("stop station %s: %w", name, err)
	}

	return nil
}

func (d Docker) runner() Runner {
	if d.Run != nil {
		return d.Run
	}

	return execRun
}

func execRun(ctx context.Context, name string, args ...string) error {
	// The command is always "docker"; its arguments come from RunArgs.
	//nolint:gosec // see above
	_, err := exec.CommandContext(ctx, name, args...).Output()
	if err == nil {
		return nil
	}

	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		stderr := string(bytes.TrimSpace(exitErr.Stderr))
		if stderr != "" {
			return fmt.Errorf("%s: %w: %s", name, err, stderr)
		}
	}

	return fmt.Errorf("%s: %w", name, err)
}

// mountSpec returns the writable bind mount of dir at [ConfigMount]. The
// --mount value is one CSV record, so a dir that holds a comma or a quote
// is quoted; a colon needs nothing, unlike in --volume.
func mountSpec(dir string) string {
	var record strings.Builder

	writer := csv.NewWriter(&record)
	_ = writer.Write([]string{ // a strings.Builder never fails a write
		"type=bind",
		"source=" + dir,
		"target=" + ConfigMount,
	})
	writer.Flush()

	return strings.TrimSuffix(record.String(), "\n")
}

// RunArgs returns the "docker run" arguments for the station, without the
// leading "docker". The environment variables come in name order, so the
// result is stable.
func RunArgs(station Station) ([]string, error) {
	switch {
	case station.Name == "":
		return nil, fmt.Errorf("%w: empty Name", ErrInvalidStation)
	case station.Image == "":
		return nil, fmt.Errorf("%w: empty Image", ErrInvalidStation)
	case station.ConfigDir == "":
		return nil, fmt.Errorf("%w: empty ConfigDir", ErrInvalidStation)
	}

	args := []string{
		"run", "--detach",
		"--name", station.Name,
		"--mount", mountSpec(station.ConfigDir),
	}

	for _, name := range slices.Sorted(maps.Keys(station.Env)) {
		args = append(args, "--env", name+"="+station.Env[name])
	}

	return append(args, station.Image), nil
}
