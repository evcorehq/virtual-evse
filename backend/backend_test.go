// SPDX-License-Identifier: MIT

package backend_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/evcorehq/virtual-evse/backend"
)

const name = "cp001"

var errFake = errors.New("fake")

func station() backend.Station {
	return backend.Station{
		Name:      name,
		Image:     "ghcr.io/evcorehq/virtual-evse:dev",
		ConfigDir: "/tmp/cp001",
		Env:       map[string]string{"B": "2", "A": "1"},
	}
}

func TestRunArgs(t *testing.T) {
	t.Parallel()

	got, err := backend.RunArgs(station())
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"run", "--detach", "--name", name,
		"--mount", "type=bind,source=/tmp/cp001,target=/etc/vevse,readonly",
		"--env", "A=1", "--env", "B=2",
		"ghcr.io/evcorehq/virtual-evse:dev",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

// A colon needs no quoting in --mount; a comma or a quote makes the field a
// quoted CSV field.
func TestRunArgs_mountQuoting(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"/tmp/a:b": "type=bind,source=/tmp/a:b,target=/etc/vevse,readonly",
		"/tmp/a,b": `type=bind,"source=/tmp/a,b",target=/etc/vevse,readonly`,
		`/tmp/a"b`: `type=bind,"source=/tmp/a""b",target=/etc/vevse,readonly`,
	}
	for dir, want := range cases {
		s := station()
		s.ConfigDir = dir

		args, err := backend.RunArgs(s)
		if err != nil {
			t.Fatal(err)
		}

		if !slices.Contains(args, want) {
			t.Errorf("dir %q: got %v, want %s", dir, args, want)
		}
	}
}

func TestRunArgs_invalid(t *testing.T) {
	t.Parallel()

	for _, change := range []func(*backend.Station){
		func(s *backend.Station) { s.Name = "" },
		func(s *backend.Station) { s.Image = "" },
		func(s *backend.Station) { s.ConfigDir = "" },
	} {
		s := station()
		change(&s)

		_, err := backend.RunArgs(s)
		if !errors.Is(err, backend.ErrInvalidStation) {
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

	args, err := backend.RunArgs(station())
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

	err := docker.Start(t.Context(), station())
	if err != nil {
		t.Fatal(err)
	}

	err = docker.Stop(t.Context(), name)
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

	docker := backend.Docker{Run: recorder(&calls, errFake)}

	err := docker.Start(t.Context(), station())
	if !errors.Is(err, errFake) {
		t.Errorf("Start: got %v", err)
	}

	err = docker.Stop(t.Context(), name)
	if !errors.Is(err, errFake) {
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

	err := backend.Docker{Run: nil}.Stop(ctx, name)
	if err == nil {
		t.Error("got nil, want an error")
	}
}
