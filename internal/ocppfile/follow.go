// SPDX-License-Identifier: MIT

package ocppfile

import (
	"bytes"
	"context"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// poll is the pause between two looks at the log. It bounds how late a
// message arrives.
const poll = 100 * time.Millisecond

const logSuffix = ".log"

// List returns the logs in dir, none when there is no dir. EVerest starts a
// new one at each boot, named by its time, so their names sort by age.
func List(dir string) map[string]bool {
	entries, _ := os.ReadDir(dir) // the folder comes with the first log
	logs := make(map[string]bool, len(entries))

	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), logSuffix) {
			logs[filepath.Join(dir, entry.Name())] = true
		}
	}

	return logs
}

// Follow calls emit for each message in the logs of dir, from the first,
// and for each new one, until ctx ends or emit returns false. When over
// closes, nothing writes to the logs any more: Follow then reads what is
// left and returns. It skips the logs in skip. The folder need not exist yet.
func Follow(
	ctx context.Context,
	over <-chan struct{},
	dir string,
	skip map[string]bool,
	emit func(Message) bool,
) {
	seen := map[string]bool{}
	maps.Copy(seen, skip)

	follower := follower{dir: dir, seen: seen, emit: emit, logs: nil}
	defer follower.close()

	tick := time.NewTicker(poll)
	defer tick.Stop()

	for follower.read() {
		select {
		case <-ctx.Done():
			return
		case <-over:
			_ = follower.read() // the last time in any case

			return
		case <-tick.C:
		}
	}
}

type follower struct {
	dir  string
	seen map[string]bool // the logs to skip, and those in logs
	emit func(Message) bool
	logs []*openLog
}

// openLog is one log file that is being read.
type openLog struct {
	file  *os.File
	rest  []byte
	split *Splitter
}

// read emits what is new and reports whether to go on.
func (f *follower) read() bool {
	f.open()

	for _, log := range f.logs {
		if !log.read(f.emit) {
			return false
		}
	}

	return true
}

// open opens the logs that are new, by age.
func (f *follower) open() {
	for _, name := range slices.Sorted(maps.Keys(List(f.dir))) {
		if f.seen[name] {
			continue
		}

		file, err := os.Open(name) //nolint:gosec // a log of our station
		if err != nil {
			continue // the next round tries again
		}

		f.seen[name] = true
		f.logs = append(f.logs, &openLog{
			file: file, rest: nil, split: NewSplitter(),
		})
	}
}

func (f *follower) close() {
	for _, log := range f.logs {
		_ = log.file.Close() // it was only read
	}
}

// read emits the messages that are complete and reports whether to go on.
// The writer can be in the middle of a line, which then waits in rest.
func (l *openLog) read(emit func(Message) bool) bool {
	data, _ := io.ReadAll(l.file) // the next round reads what is missing
	l.rest = append(l.rest, data...)

	for {
		line, rest, found := bytes.Cut(l.rest, []byte("\n"))
		if !found {
			return true
		}

		l.rest = rest

		msg, ok := l.split.Line(string(line))
		if ok && !emit(msg) {
			return false
		}
	}
}
