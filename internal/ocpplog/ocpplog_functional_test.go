//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package ocpplog_test

import (
	"os"
	"testing"

	"github.com/evcorehq/virtual-evse/internal/ocpplog"
)

// testdata/session16.log is the log EVerest 2026.10.0 wrote for a full
// 1.6 session of rig/session.sh.
func TestCheck_session16(t *testing.T) {
	t.Parallel()

	file, err := os.Open("testdata/session16.log")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = file.Close() })

	frames, err := ocpplog.Parse(file)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	for _, result := range ocpplog.Check(frames, ocpplog.Steps16()) {
		if !result.Passed {
			t.Errorf("%v", result)
		}
	}
}
