//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package server_test

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/evcorehq/virtual-evse/machine"
	"github.com/evcorehq/virtual-evse/server"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc/codes"
)

// idleFleet starts a fleet with one station and no script, inside a synctest
// bubble, and waits until the station is up.
func idleFleet(t *testing.T, srv *server.Server) {
	t.Helper()

	plan := fleetPlan()
	plan.Count, plan.Script, plan.Sessions = one, "", none

	_, err := srv.StartFleet(t.Context(), plan)
	if err != nil {
		t.Fatal(err)
	}

	synctest.Wait()
}

// want compares the codes of some answers.
func want(t *testing.T, got []codes.Code, wanted ...codes.Code) {
	t.Helper()

	if !slices.Equal(got, wanted) {
		t.Errorf("got %v, want %v", got, wanted)
	}
}

// stopFleet stops the fleet and returns the code of the answer.
func stopFleet(ctx context.Context, srv *server.Server) codes.Code {
	_, err := srv.StopFleet(ctx, &vevseapi.StopFleetRequest{})

	return codeOf(err)
}

// rebootByHand reboots the station of the fleet in the background.
func rebootByHand(t *testing.T, srv *server.Server) <-chan codes.Code {
	t.Helper()

	rebooted := make(chan codes.Code, one)

	go func() {
		_, err := srv.DoAction(t.Context(), &vevseapi.DoActionRequest{
			StationIds: []string{stationID}, Action: "reboot",
		})
		rebooted <- codeOf(err)
	}()

	return rebooted
}

// serve returns a server whose stations are all the given one.
func serve(t *testing.T, vevse server.Station) *server.Server {
	t.Helper()

	srv, err := server.New(server.Config{NewStation: func(
		server.Setup,
	) (server.Station, error) {
		return vevse, nil
	}, Machine: nil})
	if err != nil {
		t.Fatal(err)
	}

	return srv
}

// A client can stop the fleet again when a station did not stop.
func TestStopFleet_again(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		srv, slow := slowServer(t, errStop, nil)
		close(slow.start)
		idleFleet(t, srv)

		ctx := t.Context()
		got := []codes.Code{
			stopFleet(ctx, srv), stopFleet(ctx, srv), stopFleet(ctx, srv),
		}

		want(t, got, codes.Internal, codes.OK, codes.NotFound)
	})
}

// The next fleet can have the identity of a station that still reboots.
func TestStopFleet_waitsForAReboot(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		stops []error
		want  []codes.Code // of StopFleet, and of another one
	}{
		"stops": {[]error{nil}, []codes.Code{codes.OK, codes.NotFound}},
		"does not stop": {
			[]error{errStop, nil}, []codes.Code{codes.Internal, codes.OK},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				want(t, stopDuringAReboot(t, test.stops...), test.want...)
			})
		})
	}
}

// stopDuringAReboot stops a fleet while its station reboots, and then again.
// It returns the codes of the answers.
func stopDuringAReboot(t *testing.T, stops ...error) []codes.Code {
	t.Helper()

	srv, slow := slowServer(t, stops...)
	close(slow.start)
	idleFleet(t, srv)

	rebooted := rebootByHand(t, srv)

	<-slow.rebooting

	stopped := make(chan codes.Code, one)
	go func() { stopped <- stopFleet(t.Context(), srv) }()

	synctest.Wait()

	if len(stopped) != none {
		t.Error("StopFleet did not wait for the reboot")
	}

	slow.reboot <- struct{}{}

	if code := <-rebooted; code != codes.Aborted {
		t.Errorf("reboot: got %v, want Aborted", code)
	}

	return []codes.Code{<-stopped, stopFleet(t.Context(), srv)}
}

// When the reboot takes too long, a client can stop the fleet again.
func TestStopFleet_rebootHangs(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		srv, slow := slowServer(t, nil)
		close(slow.start)
		idleFleet(t, srv)

		rebooted := rebootByHand(t, srv)

		<-slow.rebooting

		first := stopFleet(t.Context(), srv)

		slow.reboot <- struct{}{}

		<-rebooted

		got := []codes.Code{first, stopFleet(t.Context(), srv)}
		if !slices.Equal(got,
			[]codes.Code{codes.DeadlineExceeded, codes.OK}) {
			t.Errorf("got %v, want DeadlineExceeded, OK", got)
		}
	})
}

// The stop goes on when the client goes away.
func TestStop_withoutTheClient(t *testing.T) {
	t.Parallel()

	for name, call := range map[string]func(
		t *testing.T, gone context.Context,
	) *server.Server{
		"StopFleet":     stopWithoutClient,
		"StartStation":  startWithoutClient,
		"RebootStation": rebootWithoutClient,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				gone, cancel := context.WithCancel(t.Context())
				cancel()

				want(t, []codes.Code{stop(t, call(t, gone))}, codes.NotFound)
			})
		})
	}
}

//nolint:contextcheck,revive // the test comes first, the client has gone
func stopWithoutClient(t *testing.T, gone context.Context) *server.Server {
	t.Helper()

	srv, slow := slowServer(t, nil)
	close(slow.start)
	idleFleet(t, srv)

	if got := stopFleet(gone, srv); got != codes.OK {
		t.Errorf("StopFleet: got %v, want OK", got)
	}

	return srv
}

// startWithoutClient starts a station that has to stop in the meantime.
//
//nolint:contextcheck,revive // the test comes first, the client has gone
func startWithoutClient(t *testing.T, gone context.Context) *server.Server {
	t.Helper()

	srv, slow := slowServer(t, nil)
	started := make(chan error, one)

	go func() {
		_, err := srv.StartStation(gone, startRequest())
		started <- err
	}()

	<-slow.starting

	_ = srv.StopAll(t.Context()) // leaves the station to its start

	close(slow.start)

	if got := codeOf(<-started); got != codes.Aborted {
		t.Errorf("StartStation: got %v, want Aborted", got)
	}

	return srv
}

// rebootWithoutClient reboots a station that does not come back.
//
//nolint:contextcheck,revive // the test comes first, the client has gone
func rebootWithoutClient(t *testing.T, gone context.Context) *server.Server {
	t.Helper()

	srv := serve(t, lostStation{slowStationWith(nil)})

	_, err := srv.StartStation(t.Context(), startRequest())
	if err != nil {
		t.Fatal(err)
	}

	_, err = srv.RebootStation(gone,
		&vevseapi.RebootStationRequest{StationId: stationID})
	if codeOf(err) != codes.DeadlineExceeded {
		t.Errorf("RebootStation: got %v, want DeadlineExceeded", err)
	}

	return srv
}

// slowStationWith returns a station that starts at once.
func slowStationWith(stops ...error) *slowStation {
	slow := &slowStation{
		Station: nil, starting: make(chan struct{}),
		start: make(chan struct{}), stops: make(chan error, len(stops)),
		rebooting: nil, reboot: nil, hasEnded: atomic.Bool{},
	}
	close(slow.start)

	for _, err := range stops {
		slow.stops <- err
	}

	return slow
}

// lostStation is a station that does not come back from a reboot.
type lostStation struct{ *slowStation }

func (lostStation) Reboot(context.Context) error {
	return station.ErrNotReady
}

// The server forgets a station of the fleet that does not come back.
func TestDoAction_doesNotComeBack(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		srv := serve(t, lostStation{slowStationWith(station.ErrNotRunning)})
		idleFleet(t, srv)

		got := <-rebootByHand(t, srv)
		if got != codes.DeadlineExceeded {
			t.Errorf("reboot: got %v, want DeadlineExceeded", got)
		}

		if got := stop(t, srv); got != codes.NotFound {
			t.Errorf("stop: got %v, want NotFound", got)
		}

		if got := stopFleet(t.Context(), srv); got != codes.OK {
			t.Errorf("StopFleet: got %v, want OK", got)
		}
	})
}

// A fleet that fills the machine is the reason that the next one is told.
func TestStartFleet_anotherRuns(t *testing.T) {
	t.Parallel()

	var room atomic.Int64

	room.Store(twoStations)

	conn, _, _ := dialOn(t,
		func(ctx context.Context) (machine.Load, error) {
			return roomFor(room.Load())(ctx)
		})
	client := vevseapi.NewFleetServiceClient(conn)

	plan := fleetPlan()
	plan.Force = false

	_, err := client.StartFleet(t.Context(), plan)
	if err != nil {
		t.Fatal(err)
	}

	room.Store(none)

	_, err = client.StartFleet(t.Context(), plan)
	if codeOf(err) != codes.AlreadyExists {
		t.Errorf("got %v, want AlreadyExists", err)
	}
}

// lateStation is a station whose first Stop is late. By then another stop has
// found that it does not run, and the next fleet has started it again.
type lateStation struct {
	*slowStation

	calls   atomic.Int32
	stopped chan struct{}
}

func (*lateStation) Start(context.Context) error { return nil }

func (l *lateStation) Stop(context.Context) error {
	const second = 2

	switch l.calls.Add(one) {
	case one:
		<-l.stopped

		return nil
	case second:
		return station.ErrNotRunning
	default:
		return nil
	}
}

// A late StopFleet forgets neither the next fleet nor its stations.
func TestStopFleet_late(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		vevse := &lateStation{
			slowStation: slowStationWith(), calls: atomic.Int32{},
			stopped: make(chan struct{}),
		}
		srv := serve(t, vevse)
		idleFleet(t, srv)

		late := make(chan codes.Code, one)
		go func() { late <- stopFleet(t.Context(), srv) }()

		synctest.Wait()

		if got := stopFleet(t.Context(), srv); got != codes.OK {
			t.Fatalf("second stop: got %v, want OK", got)
		}

		idleFleet(t, srv)
		close(vevse.stopped)

		if got := <-late; got != codes.OK {
			t.Errorf("late stop: got %v, want OK", got)
		}

		got := []codes.Code{stop(t, srv), stopFleet(t.Context(), srv)}
		if !slices.Equal(got, []codes.Code{codes.OK, codes.OK}) {
			t.Errorf("next fleet: got %v, want OK, OK", got)
		}
	})
}

// A station that reboots, or that did not stop, does not reboot.
func TestRebootStation_refused(t *testing.T) {
	t.Parallel()

	srv, slow := slowServer(t, errStop)
	close(slow.start)

	_, err := srv.StartStation(t.Context(), startRequest())
	if err != nil {
		t.Fatal(err)
	}

	rebooted := make(chan codes.Code, one)
	go func() { rebooted <- reboot(t, srv) }()

	<-slow.rebooting

	during := reboot(t, srv)
	slow.reboot <- struct{}{}

	got := []codes.Code{during, <-rebooted, stop(t, srv), reboot(t, srv)}
	want(t, got, codes.FailedPrecondition, codes.OK, codes.Internal,
		codes.FailedPrecondition)
}

// reboot reboots the station and returns the code of the answer.
func reboot(t *testing.T, srv *server.Server) codes.Code {
	t.Helper()

	_, err := srv.RebootStation(t.Context(),
		&vevseapi.RebootStationRequest{StationId: stationID})

	return codeOf(err)
}

// busyStation answers late, as one whose container stops.
type busyStation struct {
	*slowStation

	free chan struct{}
}

func (b busyStation) HasEnded(context.Context) bool {
	<-b.free

	return true
}

func TestListStations_noAnswer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		busy := busyStation{slowStationWith(nil), make(chan struct{})}
		srv := serve(t, busy)

		_, err := srv.StartStation(t.Context(), startRequest())
		if err != nil {
			t.Fatal(err)
		}

		got := states(t, srv)
		if !slices.Equal(got, []string{"cp001 running"}) {
			t.Errorf("got %q, want a running station", got)
		}

		close(busy.free)
		stop(t, srv)
	})
}
