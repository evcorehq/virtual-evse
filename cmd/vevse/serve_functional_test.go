//go:build unix && !unit && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const (
	argGRPC  = "--grpc"
	cmdServe = "serve"

	argDataDir = "--data-dir"
)

// An address that is taken is no mistake in the command line.
func TestServe_addressInUse(t *testing.T) {
	t.Parallel()

	got := runCLI(t, cmdServe, argGRPC, serveFake(t), argDataDir,
		t.TempDir())
	if got.code != exitRefused || !strings.Contains(got.stderr, "serve:") {
		t.Errorf(wrong, got)
	}
}

func TestServe_wrongAddress(t *testing.T) {
	t.Parallel()

	for _, addr := range []string{"no-address", "127.0.0.1:65536", ""} {
		got := runCLI(t, cmdServe, argGRPC, addr, argDataDir, t.TempDir())
		if got.code != exitUsage || !strings.Contains(got.stderr, argGRPC) {
			t.Errorf("%q: "+wrong, addr, got)
		}
	}
}

// fakeDocker puts a docker in PATH that knows one old container. It returns
// the file with the commands that it got.
func fakeDocker(t *testing.T) string {
	t.Helper()

	const executable = 0o700

	folder := t.TempDir()
	log := filepath.Join(folder, "log")

	err := os.WriteFile(filepath.Join(folder, "docker"), []byte(
		"#!/bin/sh\necho \"$1\" >>'"+log+
			"'\nif [ \"$1\" = ps ]; then echo old; fi\n"), executable)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", folder+":"+os.Getenv("PATH"))

	return log
}

// A closed terminal ends the server. It removes the containers of this folder
// when it starts, for a server that crashed, and when it ends.
//
//nolint:paralleltest // fakeDocker changes the environment
func TestServe_removesContainers(t *testing.T) {
	if signal.Ignored(syscall.SIGHUP) {
		t.Skip("this process ignores SIGHUP")
	}

	log := fakeDocker(t)
	stdout := &followed{
		want: `"action":"serving"`, text: strings.Builder{},
		found: make(chan struct{}),
	}
	ended := make(chan int, countOneTime)

	var stderr bytes.Buffer

	go func() {
		ended <- run([]string{
			cmdServe, argOutput, outputJSON, argGRPC, "127.0.0.1:0",
			"--backend", backendDocker, argDataDir, t.TempDir(),
		}, stdout, &stderr)
	}()

	awaitText(t, stdout.found, func() {})

	err := syscall.Kill(os.Getpid(), syscall.SIGHUP)
	if err != nil {
		t.Fatal(err)
	}

	if code := <-ended; code != exitOK {
		t.Errorf("exit %d: %s", code, stderr.String())
	}

	const want = "ps\nrm\nps\nrm\n"

	got, err := os.ReadFile(log) //nolint:gosec // a file of this test
	if err != nil || string(got) != want {
		t.Errorf("docker got %q (%v), want %q", got, err, want)
	}
}
