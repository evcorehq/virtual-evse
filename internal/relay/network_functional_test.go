//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package relay_test

import (
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/internal/relay"
)

const (
	delay = 50 * time.Millisecond
	// soon is less than any wait of a test, and more than an echo needs.
	soon = 200 * time.Millisecond
	// echoes is how often an echo crosses the network.
	echoes = 2
)

// connected returns a relay, an open connection through it, and the address
// of its CSMS, which sends back what it gets.
func connected(t *testing.T) (*relay.Relay, *connection, string) {
	t.Helper()

	csms, got := serveCSMS(t)
	started := startRelay(t)
	station := open(t, started, csms)

	go func() {
		for inside := range got {
			go func() { _, _ = io.Copy(inside, inside) }() // until the end
		}
	}()

	return started, station, csms
}

// echo sends a line and waits until it comes back.
func echo(station *connection) error {
	_, err := io.WriteString(station, hello)
	if err != nil {
		return err //nolint:wrapcheck // the test reports it
	}

	_, err = station.reader.ReadString('\n')

	return err //nolint:wrapcheck // the test reports it
}

const nothing = 0

func silence() relay.Conditions {
	return relay.Conditions{
		Delay: nothing, BytesPerSecond: nothing, BreakEvery: nothing,
		IsSilent: true,
	}
}

func bad(
	delay time.Duration, rate int, breakEvery time.Duration, isSilent bool,
) relay.Conditions {
	return relay.Conditions{
		Delay: delay, BytesPerSecond: rate, BreakEvery: breakEvery,
		IsSilent: isSilent,
	}
}

// expectSilence checks that an echo gets no answer and no error.
func expectSilence(t *testing.T, conn *connection) {
	t.Helper()

	_ = conn.SetDeadline(time.Now().Add(soon))

	err := echo(conn)
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("got %v, want no answer", err)
	}

	_ = conn.SetDeadline(time.Now().Add(limit))
}

func TestRelay_slow(t *testing.T) {
	t.Parallel()

	for name, state := range map[string]relay.Conditions{
		"delay": bad(delay, nothing, nothing, false),
		"rate": bad(nothing, len(hello)*int(time.Second/delay), nothing,
			false),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			started, conn, _ := connected(t)
			started.Degrade(state)

			began := time.Now()

			err := echo(conn)
			if took := time.Since(began); err != nil || took < echoes*delay {
				t.Errorf("took %s (%v), want %s", took, err, echoes*delay)
			}
		})
	}
}

// What a silent network holds arrives when the network is good again.
func TestRelay_silent(t *testing.T) {
	t.Parallel()

	started, conn, _ := connected(t)
	started.Degrade(silence())
	expectSilence(t, conn)

	started.Up()

	line, err := conn.reader.ReadString('\n')
	if err != nil || line != hello {
		t.Errorf("got %q, %v, want the late answer", line, err)
	}
}

func TestRelay_silentHandshake(t *testing.T) {
	t.Parallel()

	started, _, csms := connected(t)
	started.Degrade(silence())

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), network,
		addressOf(t, started))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = conn.Close() }() // the test is over

	_ = conn.SetDeadline(time.Now().Add(soon)) // a read reports it
	// The read tells.
	_, _ = io.WriteString(conn, "CONNECT "+csms+" HTTP/1.1\r\nHost: a\r\n\r\n")

	_, err = conn.Read(make([]byte, oneRead))
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("got %v, want no answer", err)
	}
}

// Down ends a silent connection, and what was on the way is lost.
func TestRelay_silentThenDown(t *testing.T) {
	t.Parallel()

	started, conn, _ := connected(t)
	started.Degrade(silence())
	expectSilence(t, conn)
	started.Down()

	expectEnd(t, theStation, conn.reader)
}

func TestRelay_breaks(t *testing.T) {
	t.Parallel()

	started, conn, csms := connected(t)
	started.Degrade(bad(nothing, nothing, delay, false))
	expectEnd(t, theStation, conn.reader)

	started.Up() // now a new one stays

	conn = open(t, started, csms)

	time.Sleep(echoes * delay)

	err := echo(conn)
	if err != nil {
		t.Error(err)
	}
}
