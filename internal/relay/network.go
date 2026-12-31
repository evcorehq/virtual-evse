// SPDX-License-Identifier: MIT

package relay

import (
	"context"
	"io"
	"math/rand/v2"
	"net"
	"sync"
	"time"
)

const none = 0

// Conditions describe a bad network. The zero value is a good one.
type Conditions struct {
	// Delay is the time that each piece of data needs, in each direction.
	Delay time.Duration
	// BytesPerSecond limits each direction. 0 means no limit.
	BytesPerSecond int
	// BreakEvery breaks every connection again and again, on average after
	// this time. The station can connect again at once. 0 means never.
	BreakEvery time.Duration
	// IsSilent lets no data through, and breaks nothing: each side only sees
	// that the other one does not answer.
	IsSilent bool
}

// line is what the connections of a relay go through.
type line struct {
	mu  sync.Mutex
	now Conditions
	// changed closes when now changes.
	changed chan struct{}
}

func newLine() *line {
	return &line{
		mu: sync.Mutex{}, now: good(), changed: make(chan struct{}),
	}
}

// good returns the conditions of a network without a problem.
func good() Conditions {
	return Conditions{
		Delay: none, BytesPerSecond: none, BreakEvery: none, IsSilent: false,
	}
}

// set changes the conditions, and returns the channel that closes at the next
// change.
func (l *line) set(next Conditions) <-chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()

	close(l.changed)
	l.now, l.changed = next, make(chan struct{})

	return l.changed
}

// during does act, unless the conditions that changed belongs to are over. They
// stay while act runs.
func (l *line) during(changed <-chan struct{}, act func()) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.changed == changed {
		act()
	}
}

func (l *line) look() (Conditions, <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.now, l.changed
}

// carry returns when the network has carried size bytes. New conditions count
// at once. It returns the error of ctx when that ends before.
func (l *line) carry(ctx context.Context, size int) error {
	began := time.Now()

	for {
		now, changed := l.look()

		select {
		case <-now.arrival(size, began):
			return ctx.Err() //nolint:wrapcheck // as is
		case <-changed:
		case <-ctx.Done():
			return ctx.Err() //nolint:wrapcheck // as is
		}
	}
}

// arrival returns a channel that tells when size bytes that left at began have
// arrived. On a silent network it never does.
func (c Conditions) arrival(size int, began time.Time) <-chan time.Time {
	if c.IsSilent {
		return nil
	}

	return time.After(c.timeFor(size) - time.Since(began))
}

// timeFor returns how long size bytes are on the way.
func (c Conditions) timeFor(size int) time.Duration {
	needed := c.Delay
	if c.BytesPerSecond > none {
		needed += time.Duration(size) * time.Second /
			time.Duration(c.BytesPerSecond)
	}

	return needed
}

// slowConn is a connection of a station over the line.
type slowConn struct {
	net.Conn

	line *line
	// ctx ends with the connection, and end ends it.
	ctx context.Context //nolint:containedctx // net.Conn takes none
	end context.CancelFunc
}

// Write sends to the station, once the data arrived.
func (c *slowConn) Write(data []byte) (int, error) {
	lost := c.arrive(len(data))
	if lost != nil {
		return none, lost
	}

	return c.Conn.Write(data) //nolint:wrapcheck // io.Copy ends with it
}

// arrive returns when size bytes arrived, or with an error when they are lost.
func (c *slowConn) arrive(size int) error { return c.line.carry(c.ctx, size) }

// slowReader reads what a station sent, once it arrived.
type slowReader struct {
	from    io.Reader
	station *slowConn
}

// Read reads the next piece. The end of the connection needs its time too.
func (s *slowReader) Read(data []byte) (int, error) {
	count, err := s.from.Read(data)

	lost := s.station.arrive(count)
	if lost != nil {
		return none, lost
	}

	return count, err //nolint:wrapcheck // io.Copy looks for io.EOF
}

// Degrade brings the network back with these conditions, in place of the
// earlier ones.
func (r *Relay) Degrade(next Conditions) {
	changed := r.line.set(next)
	r.gate.reopen()

	if next.BreakEvery > none {
		go r.breakAgain(next.BreakEvery, changed)
	}
}

// breakAgain breaks the connections until the conditions change. The times
// vary by half, so that nothing falls into step with them.
func (r *Relay) breakAgain(every time.Duration, changed <-chan struct{}) {
	const half = 2

	for {
		//nolint:gosec // no secret
		after := every/half + rand.N(every)

		select {
		case <-changed:
			return
		case <-time.After(after):
			r.line.during(changed, r.gate.cut)
		}
	}
}
