// SPDX-License-Identifier: MIT

package container

import (
	"context"
	"fmt"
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
		helper string // the ID of the container, empty without one
	)

	return func(ctx context.Context) (string, error) {
		access.Lock()
		defer access.Unlock()

		if helper == "" {
			started, err := run(ctx, docker, "run", "--detach",
				flagLabel, label(LabelDataDir, dataDir),
				"--entrypoint", "sleep", image, "infinity")
			if err != nil {
				return "", fmt.Errorf("container: start the meter: %w", err)
			}

			helper = started
		}

		text, err := run(ctx, docker, "exec", helper,
			"cat", "/proc/stat", "/proc/meminfo")
		if err != nil {
			// The next call starts a new one.
			_, _ = run(context.WithoutCancel(ctx), docker, "rm", "--force",
				helper)
			helper = ""

			return "", fmt.Errorf("container: read the machine: %w", err)
		}

		return text, nil
	}
}
