//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package backend_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/evcorehq/virtual-evse/backend"
)

// The Docker tests replace the docker CLI with a recorder, a fake Runner,
// so they are functional (docs/testing.md section 1).

const (
	dockerName  = "cp002"
	dockerImage = "ghcr.io/evcorehq/virtual-evse:dev"
)

var errRunner = errors.New("runner")

func dockerStation() backend.Station {
	return backend.Station{
		Name:      dockerName,
		Image:     dockerImage,
		ConfigDir: "/tmp/cp002",
		Env:       map[string]string{"B": "2", "A": "1"},
	}
}

type call struct {
	name string
	args []string
}

func mustRunArgs(t *testing.T) []string {
	t.Helper()

	args, err := backend.RunArgs(dockerStation())
	if err != nil {
		t.Fatal(err)
	}

	return args
}

func recorder(calls *[]call, err error) backend.Runner {
	return func(_ context.Context, command string, args ...string) error {
		*calls = append(*calls, call{name: command, args: args})

		return err
	}
}

func TestDocker_startStop(t *testing.T) {
	t.Parallel()

	var calls []call

	docker := backend.Docker{Run: recorder(&calls, nil)}

	err := docker.Start(t.Context(), dockerStation())
	if err != nil {
		t.Fatal(err)
	}

	err = docker.Stop(t.Context(), dockerName)
	if err != nil {
		t.Fatal(err)
	}

	want := []call{
		{name: "docker", args: mustRunArgs(t)},
		{name: "docker", args: []string{"rm", "--force", dockerName}},
	}
	if !slices.EqualFunc(calls, want, func(a, b call) bool {
		return a.name == b.name && slices.Equal(a.args, b.args)
	}) {
		t.Errorf("calls %v\nwant %v", calls, want)
	}
}

func TestDocker_errors(t *testing.T) {
	t.Parallel()

	var calls []call

	docker := backend.Docker{Run: recorder(&calls, errRunner)}

	err := docker.Start(t.Context(), dockerStation())
	if !errors.Is(err, errRunner) {
		t.Errorf("Start: got %v", err)
	}

	err = docker.Stop(t.Context(), dockerName)
	if !errors.Is(err, errRunner) {
		t.Errorf("Stop: got %v", err)
	}

	err = docker.Start(t.Context(), backend.Station{
		Name: "", Image: "", ConfigDir: "", Env: nil,
	})
	if !errors.Is(err, backend.ErrInvalidStation) {
		t.Errorf("Start with no name: got %v", err)
	}
}

// The default runner calls the docker CLI. With a cancelled context it
// returns an error without starting anything.
func TestDocker_defaultRunner(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := backend.Docker{Run: nil}.Stop(ctx, dockerName)
	if err == nil {
		t.Error("got nil, want an error")
	}
}
