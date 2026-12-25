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
	"time"
)

// poll is the pause between two looks at the log. It bounds how late a
// message arrives.
const poll = 100 * time.Millisecond

const logPattern = "*.log"

// List returns the logs in dir. EVerest starts a new one at each boot,
// named by its time, so their names sort by age.
func List(dir string) map[string]bool {
	names, _ := filepath.Glob(filepath.Join(dir, logPattern)) // valid pattern
	logs := make(map[string]bool, len(names))

	for _, name := range names {
		logs[name] = true
	}

	return logs
}

// Follow calls emit for each message in the logs of dir, from the first,
// and for each new one, until ctx ends or emit returns false. It skips the
// logs in skip. The folder need not exist yet.
func Follow(
	ctx context.Context,
	dir string,
	skip map[string]bool,
	emit func(Message) bool,
) {
	follower := follower{
		dir: dir, skip: maps.Clone(skip), emit: emit, logs: nil,
	}
	defer follower.close()

	tick := time.NewTicker(poll)
	defer tick.Stop()

	for follower.read() {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

type follower struct {
	dir  string
	skip map[string]bool // also the logs in logs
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
		if f.skip[name] {
			continue
		}

		file, err := os.Open(name) //nolint:gosec // a log of our station
		if err != nil {
			continue // the next round tries again
		}

		f.skip[name] = true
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
