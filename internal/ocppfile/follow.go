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

// oldest is the index of the oldest log.
const oldest = 0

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

// Run holds the logs of one run of a station, from its start to its stop.
// More logs can be in the folder: those of the runs before and after it.
type Run struct {
	dir     string
	earlier map[string]bool
	over    chan struct{}
	last    map[string]bool // set before over closes
}

// NewRun starts a run. The logs that are in dir belong to earlier runs. The
// folder need not exist yet.
func NewRun(dir string) *Run {
	return &Run{
		dir: dir, earlier: List(dir), over: make(chan struct{}), last: nil,
	}
}

// End ends the run. Call it once, when nothing writes to its logs any more
// and before the next run starts.
func (r *Run) End() {
	r.last = List(r.dir)
	close(r.over)
}

// list returns the logs of the run, and those of earlier ones.
func (r *Run) list() map[string]bool {
	logs := List(r.dir)

	select {
	case <-r.over: // logs may have those of the next run
		return r.last
	default:
		return logs
	}
}

// Follow calls emit for each message of a run, from the first, and for each
// new one, until ctx ends or emit returns false. After the end of the run it
// emits what is left and returns.
func Follow(ctx context.Context, run *Run, emit func(Message) bool) {
	follower := follower{
		run: run, seen: maps.Clone(run.earlier), emit: emit, logs: nil,
	}
	defer follower.close()

	tick := time.NewTicker(poll)
	defer tick.Stop()

	for follower.read() {
		select {
		case <-ctx.Done():
			return
		case <-run.over:
			_ = follower.read() // the last time in any case

			return
		case <-tick.C:
		}
	}
}

type follower struct {
	run  *Run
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

// read emits what is new and reports whether to go on. It keeps only the
// newest log open: EVerest writes to no other one.
func (f *follower) read() bool {
	f.open()

	for _, log := range f.logs {
		if !log.read(f.emit) {
			return false
		}
	}

	const newest = 1

	for len(f.logs) > newest {
		_ = f.logs[oldest].file.Close() // it was only read
		f.logs = slices.Delete(f.logs, oldest, newest)
	}

	return true
}

// open opens the logs that are new, by age.
func (f *follower) open() {
	for _, name := range slices.Sorted(maps.Keys(f.run.list())) {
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

	// A log that could not be opened before can be older than the others.
	slices.SortFunc(f.logs, func(a, b *openLog) int {
		return strings.Compare(a.file.Name(), b.file.Name())
	})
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
