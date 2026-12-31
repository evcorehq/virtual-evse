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

	firstLog  = "1.log"
	secondLog = "2.log"
)

// pause lets the follower look several times, and waits until it is done with
// the last look. Without the wait, that look can see a file that write has
// made but not filled yet.
func pause() {
	time.Sleep(settle)
	synctest.Wait()
}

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
		boot1 := filepath.Join(dir, firstLog)
		boot2 := filepath.Join(dir, secondLog)

		write(t, old, header+"[\"old\"]\n\n")

		run := ocppfile.NewRun(dir)
		got := []string{}

		go ocppfile.Follow(t.Context(), run, func(msg ocppfile.Message) bool {
			got = append(got, string(msg.Text))

			return true
		})

		expect := func(want ...string) {
			t.Helper()
			pause()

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

// A run with many reboots has as many logs. Follow keeps only the newest open.
func TestFollow_closesOldLogs(t *testing.T) {
	t.Parallel()

	const opened = "/proc/self/fd"

	_, err := os.Stat(opened)
	if err != nil {
		t.Skip("the open files of this process are not in /proc")
	}

	// The names in opened have no symbolic links.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	synctest.Test(t, func(t *testing.T) {
		got := follow(t, dir)

		for _, boot := range []string{"1", "2", "3"} {
			write(t, filepath.Join(dir, boot+".log"),
				header+boot+"\n\n")
			pause()
		}

		want := []string{filepath.Join(dir, "3.log")}
		if left := openIn(opened, dir); *got != "123" ||
			!slices.Equal(left, want) {
			t.Errorf("messages %q, open logs %q, want %q", *got, left, want)
		}
	})
}

// A log that can be read only later is not the newest one.
func TestFollow_lateOldLog(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		late := filepath.Join(t.TempDir(), "late")
		got := follow(t, dir)

		// Nothing can open the link while its file is not there.
		err := os.Symlink(late, filepath.Join(dir, firstLog))
		if err != nil {
			t.Fatal(err)
		}

		pause()

		newest := filepath.Join(dir, secondLog)
		for _, step := range []struct{ log, text string }{
			{newest, "2"}, {late, "1"}, {newest, "3"},
		} {
			write(t, step.log, header+step.text+"\n\n")
			pause()
		}

		if *got != "213" {
			t.Errorf("messages %q, want 213", *got)
		}
	})
}

// follow follows a run in a folder, and returns the texts that come.
func follow(t *testing.T, dir string) *string {
	t.Helper()

	run, got := ocppfile.NewRun(dir), new(string)

	go ocppfile.Follow(t.Context(), run, func(msg ocppfile.Message) bool {
		*got += string(msg.Text)

		return true
	})

	return got
}

// openIn returns the open files of this process that are in a folder.
func openIn(opened, dir string) []string {
	var names []string

	links, _ := filepath.Glob(opened + "/*") // the pattern is right
	for _, link := range links {
		name, _ := os.Readlink(link) // a file can close meanwhile
		if filepath.Dir(name) == dir {
			names = append(names, name)
		}
	}

	return names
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

		write(t, filepath.Join(dir, firstLog), header+"[\"last\"]\n\n")
		run.End()
		// The next run is not part of this one.
		write(t, filepath.Join(dir, secondLog), header+"[\"next\"]\n\n")
		<-ended

		if !slices.Equal(got, []string{`["last"]`}) {
			t.Errorf("got %q, want the last message", got)
		}
	})
}
