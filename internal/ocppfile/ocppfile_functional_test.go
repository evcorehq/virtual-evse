//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package ocppfile_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/virtual-evse/internal/ocppfile"
)

const (
	fileMode = 0o600
	dirMode  = 0o700
	settle   = time.Second
	header   = "t1: ChargePoint>CentralSystem Heartbeat \n"
)

func write(t *testing.T, name, text string) {
	t.Helper()

	//nolint:gosec // a file in the test's folder
	file, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY,
		fileMode)
	if err != nil {
		t.Fatal(err)
	}

	_, err = file.WriteString(text)
	if err != nil {
		t.Fatal(err)
	}

	err = file.Close()
	if err != nil {
		t.Fatal(err)
	}
}

func TestFollow(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		old := filepath.Join(dir, "0.log")
		boot1 := filepath.Join(dir, "1.log")
		boot2 := filepath.Join(dir, "2.log")

		write(t, old, header+"[\"old\"]\n\n")

		run := ocppfile.NewRun(dir)
		got := []string{}

		go ocppfile.Follow(t.Context(), run, func(msg ocppfile.Message) bool {
			got = append(got, string(msg.Text))

			return true
		})

		expect := func(want ...string) {
			t.Helper()
			time.Sleep(settle)
			synctest.Wait()

			if !slices.Equal(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		}

		// The writer stops in the middle of a line, and then goes on.
		write(t, boot1, "t0: SYS> Connected \n\n\n"+header+"[\n  \"a")
		expect()
		write(t, boot1, "\"\n]\n")
		expect()
		write(t, boot1, "\n")
		expect("[\n  \"a\"\n]")

		// A reboot starts a new log.
		write(t, boot2, header+"[\"b\"]\n\n"+header+"[\"c\"]\n\n")
		expect("[\n  \"a\"\n]", "[\"b\"]", "[\"c\"]")
	})
}

// Follow reads what is left when the station is over, also in a folder whose
// name looks like a pattern.
func TestFollow_over(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "[cp]")

	err := os.Mkdir(dir, dirMode)
	if err != nil {
		t.Fatal(err)
	}

	synctest.Test(t, func(t *testing.T) {
		run := ocppfile.NewRun(dir)
		ended := make(chan struct{})
		got := []string{}

		go func() {
			defer close(ended)

			ocppfile.Follow(t.Context(), run, func(msg ocppfile.Message) bool {
				got = append(got, string(msg.Text))

				return true
			})
		}()

		synctest.Wait() // Follow read the empty folder

		write(t, filepath.Join(dir, "1.log"), header+"[\"last\"]\n\n")
		run.End()
		// The next run is not part of this one.
		write(t, filepath.Join(dir, "2.log"), header+"[\"next\"]\n\n")
		<-ended

		if !slices.Equal(got, []string{`["last"]`}) {
			t.Errorf("got %q, want the last message", got)
		}
	})
}
