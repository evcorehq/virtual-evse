//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package ocpplog_test

import (
	"os"
	"testing"

	"github.com/evcorehq/virtual-evse/internal/ocpplog"
	"github.com/evcorehq/virtual-evse/profile"
)

// testdata/session16.log is the log EVerest 2026.10.0 wrote for a full
// 1.6 session of rig/session.sh.
func TestCheck_session16(t *testing.T) {
	t.Parallel()

	checkFile(t, "testdata/session16.log", profile.OCPP16)
}

// testdata/session21.log is the same for OCPP 2.1.
func TestCheck_recorded21(t *testing.T) {
	t.Parallel()

	checkFile(t, "testdata/session21.log", profile.OCPP21)
}

func checkFile(t *testing.T, name string, version profile.Version) {
	t.Helper()

	file, err := os.Open(name) //nolint:gosec // a constant of the test
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = file.Close() })

	frames, err := ocpplog.Parse(file, version)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	steps, err := ocpplog.Steps(version)
	if err != nil {
		t.Fatal(err)
	}

	results, err := ocpplog.Check(frames, version, steps)
	if err != nil {
		t.Fatal(err)
	}

	for _, result := range results {
		if !result.Passed {
			t.Errorf("%v", result)
		}
	}
}
