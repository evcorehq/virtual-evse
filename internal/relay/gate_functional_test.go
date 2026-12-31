//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package relay

import (
	"net"
	"testing"
	"testing/synctest"
	"time"
)

// A cut also ends the connection of a station that reads nothing, while the
// relay has bytes of the CSMS for it.
func TestGate_shutWhileTheStationReadsNothing(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		station, stationSide := net.Pipe()
		csms, csmsSide := net.Pipe()
		passing := newGate()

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

	station, csms := net.Pipe()
	passing := newGate()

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
