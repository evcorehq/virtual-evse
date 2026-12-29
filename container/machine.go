// SPDX-License-Identifier: MIT

package container

import (
	"context"
	"fmt"
	"hash/crc32"
	"path/filepath"
	"sync"

	"github.com/evcorehq/virtual-evse/machine"
)

// ReadMachine returns a function that reads the load of the machine that
// runs the containers. It reads inside a small container of its own, since
// that machine can be the virtual machine of Docker Desktop. [Sweep] removes
// that container.
func ReadMachine(run Runner, image, dataDir string) machine.ReadFunc {
	var (
		access sync.Mutex
		runs   bool // whether the container is there
	)

	// The name lets a failed "docker run" be cleaned up. No station has the
	// underscore after vevse.
	helper := fmt.Sprintf("vevse_meter_%08x",
		crc32.ChecksumIEEE([]byte(filepath.Clean(dataDir))))

	return func(ctx context.Context) (string, error) {
		access.Lock()
		defer access.Unlock()

		if !runs {
			_, err := run(ctx, docker, "run", "--detach", "--name", helper,
				flagLabel, ownerLabel(dataDir),
				"--entrypoint", "sleep", image, "infinity")
			if err != nil {
				_ = removeOne(ctx, run, helper) // it may be half started

				return "", fmt.Errorf("container: start the meter: %w", err)
			}

			runs = true
		}

		text, err := run(ctx, docker, "exec", helper,
			"cat", "/proc/stat", "/proc/meminfo")
		if err != nil {
			// The next call starts a new one.
			_ = removeOne(ctx, run, helper)
			runs = false

			return "", fmt.Errorf("container: read the machine: %w", err)
		}

		return text, nil
	}
}
