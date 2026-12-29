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

// The modes of the test log and its folder.
const (
	filePerm = 0o600
	dirPerm  = 0o700

	argWant = "-want"
	argOCPP = "-ocpp"
)

func TestRun_session(t *testing.T) {
	t.Parallel()

	// The name of a station can look like a file pattern.
	dir := filepath.Join(t.TempDir(), "[cp001]")

	err := os.Mkdir(dir, dirPerm)
	if err != nil {
		t.Fatal(err)
	}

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

	for _, args := range [][]string{
		{argWant, "Authorize", t.TempDir()},
		{argOCPP, "2.0.1", argWant, "TransactionUpdated", t.TempDir()},
		{argOCPP, "2.1", argWant, "TransactionUpdated", t.TempDir()},
	} {
		var stdout, stderr bytes.Buffer

		code := run(args, &stdout, &stderr)
		if code != exitFail || !strings.Contains(stdout.String(), "not sent") {
			t.Errorf("%q: exit %d, stdout %q", args, code, stdout.String())
		}
	}
}

// A text that is no OCPP-J message fails the check, and hides nothing.
func TestRun_malformed(t *testing.T) {
	t.Parallel()

	const log = "t0: CentralSystem>ChargePoint Reset\n[2,\n\n" +
		"t1: ChargePoint>CentralSystem Heartbeat\n" +
		"[2,\"1\",\"StopTransaction\",{}]\n\n" +
		"t2: CentralSystem>ChargePoint  Response\n[3,\"1\",{}]\n\n"

	dir := t.TempDir()

	err := os.WriteFile(filepath.Join(dir, "1.log"), []byte(log), filePerm)
	if err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	code := run([]string{argWant, "StopTransaction", dir}, &stdout, &stderr)
	if code != exitFail || !strings.Contains(stdout.String(), " pass ") ||
		!strings.Contains(stderr.String(), "malformed frame at t0") {
		t.Errorf("exit %d: %s%s", code, stdout.String(), stderr.String())
	}
}

func TestRun_usage(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		nil,
		{argWant, "Authorise", t.TempDir()},
		{argOCPP, "3", t.TempDir()},
	} {
		var stdout, stderr bytes.Buffer

		if code := run(args, &stdout, &stderr); code != exitUsage {
			t.Errorf("%q: exit %d, want %d", args, code, exitUsage)
		}
	}
}
