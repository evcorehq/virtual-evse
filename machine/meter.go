// SPDX-License-Identifier: MIT

package machine

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrUnreadable is the error that [Meter.Load] wraps when the text is not
// that of /proc/stat and /proc/meminfo.
var ErrUnreadable = errors.New("machine: cannot read the load")

const (
	// firstGap is the time between the two readings of the first load. A
	// shorter time says little about the CPU.
	firstGap = 500 * time.Millisecond
	// maxGap is the age above which a reading tells about the past.
	maxGap = 15 * time.Second
)

// ReadFunc returns the text of /proc/stat and /proc/meminfo, in any order.
type ReadFunc func(ctx context.Context) (string, error)

// Meter measures the load. Its methods are safe for concurrent use.
type Meter struct {
	read ReadFunc

	mu   sync.Mutex
	last sample
	// taken is when last was read, and load what it gave.
	taken time.Time
	load  Load
}

// sample is one reading. The CPU times count from the start of the machine.
type sample struct {
	cpus         int
	total, idle  int64
	memory, free int64
}

// NewMeter returns a meter that reads with read.
func NewMeter(read ReadFunc) *Meter {
	return &Meter{
		read: read,
		mu:   sync.Mutex{},
		last: sample{
			cpus:   none,
			total:  none,
			idle:   none,
			memory: none,
			free:   none,
		},
		taken: time.Time{},
		load:  Load{CPUs: none, CPU: none, Memory: none, Free: none},
	}
}

// Load returns the load since the last call. When that was long ago, or
// never, it measures for half a second. When that was a moment ago, it
// returns the same load again.
func (m *Meter) Load(ctx context.Context) (Load, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	age := time.Since(m.taken)

	switch {
	case age < firstGap && m.load.CPUs > none:
		return m.load, nil
	case age > maxGap, m.load.CPUs == none:
		// A load from before is wrong if the new one fails.
		m.load = Load{CPUs: none, CPU: none, Memory: none, Free: none}

		err := m.begin(ctx)
		if err != nil {
			return Load{}, err
		}
	default:
	}

	before := m.last

	err := m.next(ctx)
	if err != nil {
		return Load{}, err
	}

	m.load = Load{
		CPUs: m.last.cpus, CPU: m.load.CPU,
		Memory: m.last.memory, Free: m.last.free,
	}

	total := m.last.total - before.total
	if total > none {
		m.load.CPU = allBusy - float64(m.last.idle-before.idle)/float64(total)
	}

	return m.load, nil
}

// begin takes the first of two readings.
func (m *Meter) begin(ctx context.Context) error {
	err := m.next(ctx)
	if err != nil {
		return err
	}

	select {
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", ErrUnreadable, ctx.Err())
	case <-time.After(firstGap):
		return nil
	}
}

// next takes a reading.
func (m *Meter) next(ctx context.Context) error {
	text, err := m.read(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnreadable, err)
	}

	now, err := parse(text)
	if err != nil {
		return err
	}

	m.last, m.taken = now, time.Now()

	return nil
}

// The fields of a "cpu" line that count as idle: idle and iowait
// (proc_stat(5)). The guest times after steal are part of user and nice.
const (
	idleField   = 4
	ioField     = 5
	stealField  = 8
	bytesPerKiB = 1024
	base        = 10
	bits        = 64
)

// parse reads the numbers. Unknown lines have no effect.
func parse(text string) (sample, error) {
	var now sample

	for line := range strings.Lines(text) {
		fields := strings.Fields(line)
		if len(fields) > one {
			now.add(fields[none], fields[one:])
		}
	}

	if now.cpus == none || now.total == none || now.memory == none {
		return sample{}, fmt.Errorf("%w: no CPU or memory in it",
			ErrUnreadable)
	}

	return now, nil
}

// add reads the values of one line. The line "cpu" is the sum of the lines
// "cpu0", "cpu1" and so on.
func (s *sample) add(name string, values []string) {
	switch {
	case name == "cpu":
		for index, value := range values {
			s.addTime(index+one, number(value))
		}
	case strings.HasPrefix(name, "cpu"):
		s.cpus++
	case name == "MemTotal:":
		s.memory = number(values[none]) * bytesPerKiB
	case name == "MemAvailable:":
		s.free = number(values[none]) * bytesPerKiB
	default:
	}
}

func (s *sample) addTime(field int, ticks int64) {
	if field > stealField {
		return
	}

	s.total += ticks
	if field == idleField || field == ioField {
		s.idle += ticks
	}
}

// number returns the number in a field of /proc, or 0.
func number(field string) int64 {
	value, _ := strconv.ParseInt(field, base, bits) // the kernel wrote it

	return value
}
