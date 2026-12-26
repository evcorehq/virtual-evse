//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package container_test

import (
	"errors"
	"slices"
	"sync"
	"testing"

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

	for range []string{"starts it", "uses it again"} {
		_, err := read(t.Context())
		if err != nil {
			t.Fatal(err)
		}
	}

	if !slices.Contains(docker.calls[first],
		label(container.LabelDataDir, dataDir)) {
		t.Errorf("Sweep cannot find the container of %v", docker.calls[first])
	}

	docker.fail[cmdExec] = errDocker

	_, err := read(t.Context())
	if !errors.Is(err, errDocker) {
		t.Errorf("exec: %v", err)
	}

	docker.fail = map[string]error{cmdRun: errDocker}

	_, err = read(t.Context())
	if !errors.Is(err, errDocker) {
		t.Errorf("run: %v", err)
	}

	// One container serves all calls, until a call fails.
	want := []string{cmdRun, cmdExec, cmdExec, cmdExec, cmdRemove, cmdRun}
	if got := docker.commands(); !slices.Equal(got, want) {
		t.Errorf("docker %v, want %v", got, want)
	}
}
