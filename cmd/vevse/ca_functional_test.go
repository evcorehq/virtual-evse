//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/evcorehq/virtual-evse/fleet"
)

const (
	cmdCA       = "ca"
	cmdCreate   = "create"
	argDir      = "--dir"
	argOwner    = "--organization"
	ownerOfTest = "evcore"
)

// A fleet can use the CA, and only the user can read its key.
func TestCACreate(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	keyPath := filepath.Join(folder, fileStationCAKey)

	made := runCLI(t, cmdCA, cmdCreate, argOwner, ownerOfTest, argDir, folder)
	if made.code != exitOK || !strings.Contains(made.stdout, keyPath) {
		t.Fatalf("got %+v", made)
	}

	certificate, err := os.ReadFile( //nolint:gosec // a test folder
		filepath.Join(folder, fileStationCA))
	if err != nil {
		t.Fatal(err)
	}

	key, err := os.ReadFile(keyPath) //nolint:gosec // a test folder
	if err != nil {
		t.Fatal(err)
	}

	_, err = fleet.ParseStationCA(string(certificate), string(key))
	if err != nil {
		t.Error(err)
	}

	wantPrivate(t, keyPath)
}

// wantPrivate checks that only the user can read a file. Windows has no such
// modes: there the file has the access rights of its folder.
func wantPrivate(t *testing.T, path string) {
	t.Helper()

	if runtime.GOOS == "windows" {
		return
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != keyMode {
		t.Errorf("%s has the mode %v", path, info.Mode())
	}
}

// Each file is there already in one of the runs. The other one is not left.
func TestCACreate_replacesNothing(t *testing.T) {
	t.Parallel()

	for _, name := range []string{fileStationCA, fileStationCAKey} {
		folder := folderWith(t, name)

		got := runCLI(t, cmdCA, cmdCreate, argOwner, ownerOfTest, argDir,
			folder)
		if got.code != exitRefused {
			t.Errorf("%s: got %+v, want exit code %d", name, got, exitRefused)
		}

		files, err := os.ReadDir(folder)
		if err != nil || len(files) != len([]string{name}) {
			t.Errorf("%s: the folder has %v, %v", name, files, err)
		}
	}
}

// folderWith returns a new folder with one file.
func folderWith(t *testing.T, name string) string {
	t.Helper()

	folder := t.TempDir()

	err := os.WriteFile(filepath.Join(folder, name), []byte(name), fileMode)
	if err != nil {
		t.Fatal(err)
	}

	return folder
}

// A closed file takes no data, as a full disk.
func TestFill_leavesNoFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), fileStationCA)

	file, err := os.Create(path) //nolint:gosec // a test folder
	if err != nil {
		t.Fatal(err)
	}

	_ = file.Close()

	err = fill(file, []byte(ownerOfTest))
	if !errors.Is(err, errFailed) {
		t.Errorf("got %v, want errFailed", err)
	}

	_, err = os.Stat(path)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the file is left: %v", err)
	}
}

func TestCACreate_wrongUsage(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{cmdCA, cmdCreate},
		{cmdCA, cmdCreate, argOwner, ""},
		{cmdCA, cmdCreate, argOwner, ownerOfTest, "--days", "0"},
		// More days than a time.Duration holds.
		{cmdCA, cmdCreate, argOwner, ownerOfTest, "--days", "106752"},
	} {
		got := runCLI(t, args...)
		if got.code != exitUsage {
			t.Errorf("%v: got %+v, want exit code %d", args, got, exitUsage)
		}
	}
}
