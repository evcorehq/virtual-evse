//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// filePerm is the mode of the test log.
const filePerm = 0o600

func TestRun_session(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	log, err := os.ReadFile("../../ocpplog/testdata/session16.log")
	if err != nil {
		t.Fatal(err)
	}

	// EVerest puts colons in the name; Windows refuses them, so the test
	// uses dashes.
	name := filepath.Join(dir, "2026-12-21T18-45-34.183Z.log")

	err = os.WriteFile(name, log, filePerm) //nolint:gosec // a temp folder
	if err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	code := run([]string{dir}, &stdout, &stderr)
	if code != exitPass {
		t.Fatalf("exit %d: %s%s", code, stdout.String(), stderr.String())
	}

	const steps = 5
	if strings.Count(stdout.String(), " pass ") != steps {
		t.Errorf("stdout:\n%s", stdout.String())
	}
}

func TestRun_missingStep(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer

	code := run([]string{"-want", "Authorize", t.TempDir()}, &stdout, &stderr)
	if code != exitFail || !strings.Contains(stdout.String(), "not sent") {
		t.Errorf("exit %d, stdout %q", code, stdout.String())
	}
}

func TestRun_usage(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer

	if code := run(nil, &stdout, &stderr); code != exitUsage {
		t.Errorf("exit %d, want %d", code, exitUsage)
	}
}
