//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package server

import (
	"sync"
	"testing"
)

// memberID is the identity that both fleets of the test have.
const memberID = "cp001"

// runWith returns a fleet with one station and the entry of that station.
func runWith() (*fleetRun, *entry) {
	var noSetup Setup

	run := &fleetRun{
		fleet: nil, stationIDs: []string{memberID}, cancel: nil, done: nil,
	}
	member := &entry{
		station: nil, setup: noSetup, ready: true, inFleet: true,
		rebooted: nil, isRebooting: false, isUnwanted: false, isLeft: false,
	}

	return run, member
}

// become makes run the fleet of the server, with one station.
func become(srv *Server, run *fleetRun, member *entry) {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	srv.fleet = run
	srv.stations[memberID] = member
}

// takeLate takes the stations of a fleet that may have ended, and checks that
// none is of another fleet.
func takeLate(t *testing.T, srv *Server, run *fleetRun, member *entry) {
	t.Helper()

	got, isCurrent := srv.takeStations(run, run.stationIDs)
	if isCurrent && got[memberID] != member {
		t.Error("a late stop took the station of the next fleet")
	}
}

// A StopFleet call can still be on its way when another call has stopped the
// fleet and a new one has started with the same identities. It takes the
// stations of its own fleet or none.
func TestTakeStations_nextFleet(t *testing.T) {
	t.Parallel()

	const lateStops = 50

	srv, err := New(Config{
		NewStation: func(Setup) (Station, error) { return nil, errNoFleet },
		Machine:    nil,
	})
	if err != nil {
		t.Fatal(err)
	}

	oldRun, oldMember := runWith()
	newRun, newMember := runWith()

	become(srv, oldRun, oldMember)

	var calls sync.WaitGroup

	begin := make(chan struct{})

	for range lateStops {
		calls.Go(func() {
			<-begin

			takeLate(t, srv, oldRun, oldMember)
		})
	}

	calls.Go(func() {
		<-begin
		become(srv, newRun, newMember)
	})

	close(begin)
	calls.Wait()

	got, isCurrent := srv.takeStations(oldRun, oldRun.stationIDs)
	if isCurrent || got != nil {
		t.Error("the old fleet still has a station")
	}

	got, _ = srv.takeStations(newRun, newRun.stationIDs)
	if got[memberID] != newMember {
		t.Error("the next fleet does not have its station")
	}
}
