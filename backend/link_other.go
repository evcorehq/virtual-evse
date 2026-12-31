//go:build unix && !linux

// SPDX-License-Identifier: MIT

package backend

import (
	"context"
	"fmt"
)

// makeLinks needs Linux.
func makeLinks(_ context.Context, names []string) error {
	if len(names) == noEnv {
		return nil
	}

	return fmt.Errorf("%w: it needs Linux", ErrNoLink)
}
