//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package container_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/virtual-evse/container"
)

func TestReadMachine(t *testing.T) {
	t.Parallel()

	const cmdExec = "exec"

	docker := &fakeDocker{
		address: "", left: "", fail: map[string]error{}, mu: sync.Mutex{},
		calls: nil,
	}
	read := container.ReadMachine(docker.run, image, dataDir)

	_, startErr := read(t.Context()) // starts it

	_, err := read(t.Context()) // uses it again
	if startErr != nil || err != nil {
		t.Fatal(startErr, err)
	}

	if !slices.Contains(docker.calls[first],
		label(container.LabelDataDir, dataDir)) {
		t.Errorf("Sweep cannot find the container of %v", docker.calls[first])
	}

	name := docker.calls[first][slices.Index(docker.calls[first],
		"--name")+one]

	docker.fail[cmdExec] = errDocker

	_, err = read(t.Context())
	if !errors.Is(err, errDocker) {
		t.Errorf("exec: %v", err)
	}

	docker.fail = map[string]error{cmdRun: errDocker}

	_, err = read(t.Context())
	if !errors.Is(err, errDocker) {
		t.Errorf("run: %v", err)
	}

	// One container serves all calls, until a call fails.
	// A failed call leaves none behind.
	want := []string{
		cmdRun, cmdExec, cmdExec, cmdExec, cmdRemove, cmdRun, cmdRemove,
	}
	if got := docker.commands(); !slices.Equal(got, want) {
		t.Errorf("docker %v, want %v", got, want)
	}

	wantRemoved := []string{cmdRemove, force, name}
	if got := docker.last(); !slices.Equal(got, wantRemoved) {
		t.Errorf("docker %v, want %v", got, wantRemoved)
	}
}

// hang is a docker that starts a container and then answers nothing.
func hang(ctx context.Context, _ string, args ...string) (string, error) {
	if args[first] == cmdRun {
		return "c0ffee", nil
	}

	<-ctx.Done()

	return "", ctx.Err() //nolint:wrapcheck // as the real one
}

// A docker that does not answer holds up a reading only for a while.
func TestReadMachine_dockerHangs(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		began := time.Now()

		_, err := container.ReadMachine(hang, image, dataDir)(ctx)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v, want DeadlineExceeded", err)
		}

		if took := time.Since(began); took > time.Minute {
			t.Errorf("the reading took %s", took)
		}
	})
}
