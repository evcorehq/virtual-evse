//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package backend_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/evcorehq/virtual-evse/backend"
)

const (
	name  = "cp001"
	image = "ghcr.io/evcorehq/virtual-evse:dev"
)

func station() backend.Station {
	return backend.Station{
		Name:      name,
		Image:     image,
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
		image,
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
