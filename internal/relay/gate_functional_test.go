//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package relay

import (
	"context"
	"net"
	"testing"
	"testing/synctest"
	"time"
)

// overLine returns the side of the relay of a connection to a station.
func overLine(t *testing.T, conn net.Conn) *slowConn {
	t.Helper()

	ctx, end := context.WithCancel(t.Context())
	t.Cleanup(end)

	return &slowConn{Conn: conn, line: newLine(), ctx: ctx, end: end}
}

// A cut also ends the connection of a station that reads nothing, while the
// relay has bytes of the CSMS for it.
func TestGate_shutWhileTheStationReadsNothing(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		station, end := net.Pipe()
		stationSide := overLine(t, end)
		csms, csmsSide := net.Pipe()
		passing := newGate(newLine())

		if !passing.keep(csmsSide, stationSide, passing.count()) {
			t.Fatal("the network is down")
		}

		done := make(chan struct{})

		go func() {
			defer close(done)

			pass(stationSide, stationSide, csmsSide)
		}()

		_, err := csms.Write([]byte("a call"))
		if err != nil {
			t.Fatal(err)
		}

		synctest.Wait() // the relay waits for the station now
		passing.shut()

		select {
		case <-done:
		case <-time.After(drainLimit + time.Second):
			t.Error("the connection of the station is still open")
		}

		_ = station.Close() // ends pass in any case

		<-done
	})
}

// A cut also refuses a station that was still connecting, when the network is
// back before its connection is there.
func TestGate_cutWhileConnecting(t *testing.T) {
	t.Parallel()

	end, csms := net.Pipe()
	station := overLine(t, end)
	passing := newGate(newLine())

	before := passing.count()
	passing.shut()
	passing.reopen()

	if passing.keep(csms, station, before) {
		t.Error("the connection from before the cut is open")
	}

	if !passing.keep(csms, station, passing.count()) {
		t.Error("the connection from after the cut is refused")
	}
}
