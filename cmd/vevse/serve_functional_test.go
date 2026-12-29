//go:build unix && !unit && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"strings"
	"testing"
)

const argGRPC = "--grpc"

// An address that is taken is no mistake in the command line.
func TestServe_addressInUse(t *testing.T) {
	t.Parallel()

	got := runCLI(t, "serve", argGRPC, serveFake(t), "--data-dir",
		t.TempDir())
	if got.code != exitRefused || !strings.Contains(got.stderr, "serve:") {
		t.Errorf(wrong, got)
	}
}

func TestServe_wrongAddress(t *testing.T) {
	t.Parallel()

	for _, addr := range []string{"no-address", "127.0.0.1:65536", ""} {
		got := runCLI(t, "serve", argGRPC, addr, "--data-dir", t.TempDir())
		if got.code != exitUsage || !strings.Contains(got.stderr, argGRPC) {
			t.Errorf("%q: "+wrong, addr, got)
		}
	}
}
