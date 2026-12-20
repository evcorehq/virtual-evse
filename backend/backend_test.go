// SPDX-License-Identifier: MIT

package runtime_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/evcorehq/virtual-evse/runtime"
)

const name = "cp001"

var errFake = errors.New("fake")

func station() runtime.Station {
	return runtime.Station{
		Name:      name,
		Image:     "ghcr.io/evcorehq/virtual-evse:dev",
		ConfigDir: "/tmp/cp001",
		Env:       map[string]string{"B": "2", "A": "1"},
	}
}

func TestRunArgs(t *testing.T) {
	t.Parallel()

	got, err := runtime.RunArgs(station())
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"run", "--detach", "--name", name,
		"--volume", "/tmp/cp001:/etc/vevse:ro",
		"--env", "A=1", "--env", "B=2",
		"ghcr.io/evcorehq/virtual-evse:dev",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestRunArgs_invalid(t *testing.T) {
	t.Parallel()

	for _, change := range []func(*runtime.Station){
		func(s *runtime.Station) { s.Name = "" },
		func(s *runtime.Station) { s.Image = "" },
		func(s *runtime.Station) { s.ConfigDir = "" },
	} {
		s := station()
		change(&s)

		_, err := runtime.RunArgs(s)
		if !errors.Is(err, runtime.ErrInvalidStation) {
			t.Errorf("got %v, want ErrInvalidStation", err)
		}
	}
}

type call struct {
	name string
	args []string
}

func mustRunArgs(t *testing.T) []string {
	t.Helper()

	args, err := runtime.RunArgs(station())
	if err != nil {
		t.Fatal(err)
	}

	return args
}

func recorder(calls *[]call, err error) runtime.Runner {
	return func(_ context.Context, command string, args ...string) error {
		*calls = append(*calls, call{name: command, args: args})

		return err
	}
}

func TestDocker_startStop(t *testing.T) {
	t.Parallel()

	var calls []call

	backend := runtime.Docker{Run: recorder(&calls, nil)}

	err := backend.Start(t.Context(), station())
	if err != nil {
		t.Fatal(err)
	}

	err = backend.Stop(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}

	want := []call{
		{name: "docker", args: mustRunArgs(t)},
		{name: "docker", args: []string{"rm", "--force", name}},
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

	backend := runtime.Docker{Run: recorder(&calls, errFake)}

	err := backend.Start(t.Context(), station())
	if !errors.Is(err, errFake) {
		t.Errorf("Start: got %v", err)
	}

	err = backend.Stop(t.Context(), name)
	if !errors.Is(err, errFake) {
		t.Errorf("Stop: got %v", err)
	}

	err = backend.Start(t.Context(), runtime.Station{
		Name: "", Image: "", ConfigDir: "", Env: nil,
	})
	if !errors.Is(err, runtime.ErrInvalidStation) {
		t.Errorf("Start with no name: got %v", err)
	}
}

// The default runner calls the docker CLI. With a cancelled context it
// returns an error without starting anything.
func TestDocker_defaultRunner(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := runtime.Docker{Run: nil}.Stop(ctx, name)
	if err == nil {
		t.Error("got nil, want an error")
	}
}
