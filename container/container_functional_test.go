//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package container_test

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/container"
	"github.com/evcorehq/virtual-evse/fault"
	"github.com/evcorehq/virtual-evse/internal/testutil"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/server"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// These tests replace the docker CLI with a recording Runner, and the
// container with a server on testutil's fakes, on a port of 127.0.0.1
// (docs/testing.md section 1).

const (
	stationID = "cp001"
	image     = "virtual-evse:test"
	user      = "1000:1000"
	evse1     = 1
	noEVSE    = 7
	maxA      = 32
	carA      = 16
	waitLimit = 5 * time.Second
	pushEvery = 10 * time.Millisecond
	cmdRun    = "run"
	cmdRemove = "rm"
	cmdPort   = "port"
	cmdList   = "ps"
	force     = "--force"
	dataDir   = "/data"
	first     = 0
	noPower   = 0
	one       = 1
	two       = 2
)

var (
	errDocker = errors.New("no docker")
	// errNameTaken has the text of docker.
	errNameTaken = errors.New(
		`conflict. The container name "/vevse-cp001" is already in use`)
)

// fakeDocker answers "docker port" with the address of the fake container
// and records every command.
type fakeDocker struct {
	address string
	left    string
	fail    map[string]error

	mu    sync.Mutex
	calls [][]string
}

func (f *fakeDocker) run(
	ctx context.Context,
	_ string,
	args ...string,
) (string, error) {
	if ctx.Err() != nil { // no command runs any more
		return "", ctx.Err() //nolint:wrapcheck // a fake
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, args)

	err := f.fail[args[first]]
	if err != nil {
		return "", err
	}

	switch args[first] {
	case cmdPort:
		return f.address, nil
	case cmdList:
		return f.left, nil
	case cmdRun:
		return "c0ffee", nil
	default:
		return "", nil
	}
}

func (f *fakeDocker) setFailure(command string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.fail[command] = err
}

// commands returns the docker subcommands, in order.
func (f *fakeDocker) commands() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	names := make([]string, len(f.calls))
	for index, call := range f.calls {
		names[index] = call[first]
	}

	return names
}

func (f *fakeDocker) last() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls[len(f.calls)-one]
}

// inside serves the station API as the container does.
func inside(t *testing.T) (*fakeDocker, *testutil.Stations) {
	t.Helper()

	stations := testutil.NewStations(t.TempDir())

	srv, err := server.New(server.Config{
		NewStation: stations.New, Machine: nil,
	})
	if err != nil {
		t.Fatal(err)
	}

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	grpcServer := grpc.NewServer()
	vevseapi.RegisterStationServiceServer(grpcServer, srv)

	go func() { _ = grpcServer.Serve(listener) }() // ends with Stop

	t.Cleanup(func() {
		_ = srv.StopAll(context.Background()) // the test is over

		grpcServer.Stop()
	})

	return &fakeDocker{
		address: listener.Addr().String(), left: "",
		fail: map[string]error{}, mu: sync.Mutex{}, calls: nil,
	}, stations
}

func label(name, value string) string { return name + "=" + value }

func config(t *testing.T, docker *fakeDocker) container.Config {
	t.Helper()

	return container.Config{
		Relay: true,
		Profile: profile.Profile{
			OCPPVersion:       profile.OCPP16,
			StationID:         stationID,
			CSMSURL:           "ws://host.docker.internal:9000/",
			SecurityProfile:   profile.SecurityProfileNone,
			BasicAuthPassword: "",
			EVSEs:             evse1,
			ConnectorType:     "cType2",
			MaxCurrentA:       maxA,
			Phases:            profile.ThreePhases,
			DCPowerW:          noPower,
			DCVoltageV:        noPower,
			Vendor:            "evcore",
			Model:             "virtual-evse",
			FirmwareVersion:   "0.1",
			MeterInterval:     time.Minute,
			CSMSRootCA:        "",
			Certificate:       "",
			CertificateKey:    "",
			OrganizationName:  "",
			CountryName:       "",
		},
		Demand: carsim.Demand{
			CurrentA: carA, Phases: carsim.ThreePhases,
		},
		DataDir: t.TempDir(),
		Folder:  "",
		Image:   image,
		User:    user,
		Run:     docker.run,
		Dial:    container.Dial,
	}
}

func started(
	t *testing.T,
	docker *fakeDocker,
) (*container.Station, container.Config) {
	t.Helper()

	cfg := config(t, docker)

	vevse, err := container.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	err = vevse.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}

	return vevse, cfg
}

func TestStation_startAndStop(t *testing.T) {
	t.Parallel()

	docker, stations := inside(t)
	vevse, cfg := started(t, docker)

	want := []string{
		cmdRun, "--detach", "--name", "vevse-cp001",
		"--label", label(container.LabelDataDir, filepath.ToSlash(cfg.DataDir)),
		"--label", label(container.LabelStation, stationID),
		"--publish", "127.0.0.1::50051",
		"--add-host", "host.docker.internal:host-gateway",
		"--mount", "type=bind,source=" +
			filepath.Join(cfg.DataDir, stationID) +
			",target=/var/lib/vevse/cp001",
		"--user", user, image,
	}
	if got := docker.calls[first]; !slices.Equal(got, want) {
		t.Errorf("docker run: got %v\nwant %v", got, want)
	}

	if !errors.Is(vevse.Start(t.Context()), station.ErrRunning) {
		t.Error("second Start: want ErrRunning")
	}

	err := vevse.Stop(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got := len(stations.Runtime.Stopped()); got != one {
		t.Errorf("EVerest stopped %d times before the removal, want 1", got)
	}

	wantLast := []string{cmdRemove, force, "vevse-cp001"}
	if got := docker.last(); !slices.Equal(got, wantLast) {
		t.Errorf("last command: got %v, want %v", got, wantLast)
	}

	if !errors.Is(vevse.Stop(t.Context()), station.ErrNotRunning) {
		t.Error("second Stop: want ErrNotRunning")
	}
}

// Stop tries again to remove a container that docker could not remove.
func TestStop_again(t *testing.T) {
	t.Parallel()

	docker, _ := inside(t)
	vevse, _ := started(t, docker)

	docker.setFailure(cmdRemove, errDocker)

	err := vevse.Stop(t.Context())
	if !errors.Is(err, errDocker) {
		t.Errorf("got %v, want errDocker", err)
	}

	if !errors.Is(vevse.Start(t.Context()), station.ErrRunning) {
		t.Error("Start next to the old container: want ErrRunning")
	}

	docker.setFailure(cmdRemove, nil)

	err = vevse.Stop(t.Context())
	if err != nil {
		t.Errorf("second Stop: %v", err)
	}

	if !errors.Is(vevse.Stop(t.Context()), station.ErrNotRunning) {
		t.Error("third Stop: want ErrNotRunning")
	}
}

func TestStation_actions(t *testing.T) {
	t.Parallel()

	docker, stations := inside(t)
	vevse, _ := started(t, docker)
	demand := carsim.Demand{CurrentA: maxA, Phases: carsim.SinglePhase}
	token := station.Token{Value: "AABBCCDD", Type: station.TokenISO14443}

	for name, call := range map[string]func(int) error{
		"plug in": vevse.PlugIn,
		"unplug":  vevse.Unplug,
		"pause":   vevse.Pause,
		"resume":  vevse.Resume,
		"fault":   vevse.CarFault,
		"demand":  func(n int) error { return vevse.SetDemand(n, demand) },
		"token":   func(n int) error { return vevse.PresentToken(n, token) },
	} {
		_ = vevse.PlugIn(evse1) // most actions need a car
		before := len(stations.Bus(stationID).Published())

		err := call(evse1)
		if err != nil || len(stations.Bus(stationID).Published()) == before {
			t.Errorf("%s: nothing reached EVerest: %v", name, err)
		}

		err = call(noEVSE)
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s at EVSE 7: got %v, want InvalidArgument", name, err)
		}
	}
}

func TestStation_faults(t *testing.T) {
	t.Parallel()

	docker, _ := inside(t)
	vevse, _ := started(t, docker)

	err := vevse.RaiseFault(evse1, fault.Tilt)
	got, listErr := vevse.Faults()
	want := []station.FaultAt{{EVSE: evse1, Fault: fault.Tilt}}

	if err != nil || listErr != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v, %v, want %v", got, err, listErr, want)
	}

	err = vevse.ClearFault(evse1, "")
	got, listErr = vevse.Faults()

	if err != nil || listErr != nil || !slices.Equal(got, nil) {
		t.Errorf("after the clear: got %v, %v, %v", got, err, listErr)
	}
}

func TestStation_network(t *testing.T) {
	t.Parallel()

	docker, _ := inside(t)
	vevse, _ := started(t, docker)

	bad := station.Network{
		Delay: time.Second, BytesPerSecond: maxA, BreakEvery: time.Minute,
		IsSilent: true,
	}

	err := vevse.DegradeNetwork(bad)
	got, stateErr := vevse.NetworkState()

	if err != nil || stateErr != nil || got.Network != bad || got.IsDown {
		t.Errorf("got %+v, %v, %v, want %+v", got, err, stateErr, bad)
	}

	err = errors.Join(vevse.NetworkDown(), vevse.NetworkUp())
	if err != nil {
		t.Error(err)
	}
}

func TestStation_events(t *testing.T) {
	t.Parallel()

	docker, stations := inside(t)
	vevse, _ := started(t, docker)

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	events, err := vevse.Events(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// One push is enough: Events returns once the watcher is registered.
	stations.Bus(stationID).Push(testutil.EventsFilter,
		testutil.Event(evse1, station.ChargingStarted, "session-1"))

	got := <-events
	if got.Name != station.ChargingStarted || got.EVSE != evse1 ||
		got.SessionID != "session-1" || got.Time.IsZero() {
		t.Errorf("got %+v", got)
	}

	err = vevse.Stop(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if _, open := <-events; open {
		t.Error("the channel stays open after Stop")
	}
}

func TestStation_notRunning(t *testing.T) {
	t.Parallel()

	docker, _ := inside(t)

	vevse, err := container.New(config(t, docker))
	if err != nil {
		t.Fatal(err)
	}

	if !errors.Is(vevse.PlugIn(evse1), station.ErrNotRunning) {
		t.Error("PlugIn: want ErrNotRunning")
	}

	_, err = vevse.Events(t.Context())
	if !errors.Is(err, station.ErrNotRunning) {
		t.Errorf("Events: got %v, want ErrNotRunning", err)
	}
}

func TestStart_failureLeavesNoContainer(t *testing.T) {
	t.Parallel()

	for _, command := range []string{cmdRun, cmdPort} {
		docker, _ := inside(t)
		docker.fail[command] = errDocker

		vevse, err := container.New(config(t, docker))
		if err != nil {
			t.Fatal(err)
		}

		err = vevse.Start(t.Context())
		if !errors.Is(err, errDocker) {
			t.Errorf("%s fails: got %v, want errDocker", command, err)
		}

		if docker.last()[first] != cmdRemove {
			t.Errorf("%s fails: commands %v, want rm at the end", command,
				docker.commands())
		}
	}
}

func TestStart_keepsAContainerOfSomebodyElse(t *testing.T) {
	t.Parallel()

	docker, _ := inside(t)
	docker.fail[cmdRun] = errNameTaken

	vevse, err := container.New(config(t, docker))
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err == nil {
		t.Fatal("Start: want an error")
	}

	if slices.Contains(docker.commands(), cmdRemove) {
		t.Error("Start removed a container that it did not create")
	}
}

// An earlier start can leave a container that docker could not remove.
func TestStart_afterOneThatLeftItsContainer(t *testing.T) {
	t.Parallel()

	docker, _ := inside(t)
	cfg := config(t, docker)
	docker.left = "0ldc0ffee"
	docker.setFailure(cmdRun, errNameTaken)

	// The name is free after the removal.
	cfg.Run = func(
		ctx context.Context, name string, args ...string,
	) (string, error) {
		if args[first] == cmdRemove {
			docker.setFailure(cmdRun, nil)
		}

		return docker.run(ctx, name, args...)
	}

	vevse, err := container.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	want := []string{cmdRun, cmdList, cmdRemove, cmdRun, cmdPort}
	if got := docker.commands(); !slices.Equal(got, want) {
		t.Errorf("docker %v, want %v", got, want)
	}

	wantFilter(t, docker.calls[one], container.LabelDataDir,
		filepath.ToSlash(cfg.DataDir))
	wantFilter(t, docker.calls[one], container.LabelStation, stationID)

	// The name can belong to a container of somebody else by now.
	want = []string{cmdRemove, force, docker.left}
	if got := docker.calls[two]; !slices.Equal(got, want) {
		t.Errorf("docker %v, want %v", got, want)
	}
}

// wantFilter checks that a "docker ps" filters by a label.
func wantFilter(t *testing.T, list []string, name, value string) {
	t.Helper()

	if !slices.Contains(list, "label="+label(name, value)) {
		t.Errorf("ps %v does not filter by %s", list, name)
	}
}

func TestStart_endsWithItsContext(t *testing.T) {
	t.Parallel()

	docker, _ := inside(t)
	docker.address = "127.0.0.1:1" // nothing listens there

	vevse, err := container.New(config(t, docker))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), pushEvery)
	defer cancel()

	err = vevse.Start(ctx)
	if status.Code(errors.Unwrap(err)) != codes.DeadlineExceeded {
		t.Errorf("got %v, want DeadlineExceeded", err)
	}

	if docker.last()[first] != cmdRemove {
		t.Errorf("commands %v, want rm at the end", docker.commands())
	}
}

func TestSweep(t *testing.T) {
	t.Parallel()

	docker, _ := inside(t)

	err := container.Sweep(t.Context(), docker.run, dataDir)
	if err != nil {
		t.Fatal(err)
	}

	if got := docker.commands(); !slices.Equal(got, []string{cmdList}) {
		t.Errorf("nothing left: commands %v, want only ps", got)
	}

	wantFilter(t, docker.last(), container.LabelDataDir, dataDir)

	docker.left = "aaa\nbbb"

	// The folder can be written in another way than before.
	err = container.Sweep(t.Context(), docker.run, dataDir+"/")
	if err != nil {
		t.Fatal(err)
	}

	wantFilter(t, docker.calls[one], container.LabelDataDir, dataDir)

	// A container of v0.3.0 has the folder as it was written.
	wantFilter(t, docker.calls[len(docker.calls)-two], container.LabelDataDir,
		dataDir+"/")

	want := []string{cmdRemove, force, "aaa", "bbb"}
	if got := docker.last(); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSweep_error(t *testing.T) {
	t.Parallel()

	for _, command := range []string{cmdList, cmdRemove} {
		docker, _ := inside(t)
		docker.left = "aaa"
		docker.fail[command] = errDocker

		err := container.Sweep(t.Context(), docker.run, dataDir)
		if !errors.Is(err, errDocker) {
			t.Errorf("%s fails: got %v, want errDocker", command, err)
		}
	}
}

func TestExec(t *testing.T) {
	t.Parallel()

	out, err := container.Exec(t.Context(), "go", "env", "GOOS")
	if err != nil || out == "" || strings.ContainsAny(out, "\r\n") {
		t.Errorf("go env GOOS: got %q, %v", out, err)
	}

	_, err = container.Exec(t.Context(), "go", "no-such-command")
	if !errors.Is(err, container.ErrDocker) ||
		!strings.Contains(err.Error(), "no-such-command") {
		t.Errorf("got %v, want ErrDocker with the text of the command", err)
	}

	_, err = container.Exec(t.Context(), "no-such-program")
	if !errors.Is(err, container.ErrDocker) {
		t.Errorf("got %v, want ErrDocker", err)
	}
}

// A caller sees that the time ran out, and what docker said until then, also
// when docker is a script whose child goes on.
func TestExec_endsWithItsContext(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("a shell script")
	}

	const (
		script = "#!/bin/sh\necho taken >&2\nsleep 60 &\n: >\"$1\"\nwait\n"
		mode   = 0o700
	)

	program := filepath.Join(t.TempDir(), "docker")

	err := os.WriteFile(program, []byte(script), mode)
	if err != nil {
		t.Fatal(err)
	}

	ready := filepath.Join(t.TempDir(), "ready") // the child runs

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	ended := make(chan error, one)

	go func() {
		_, err := container.Exec(ctx, program, ready)
		ended <- err
	}()

	awaitFile(t, ready)
	cancel()

	select {
	case err = <-ended:
	case <-time.After(waitLimit):
		t.Fatal("Exec waits for the child")
	}

	if !errors.Is(err, context.Canceled) ||
		!errors.Is(err, container.ErrDocker) ||
		!strings.Contains(err.Error(), "taken") {
		t.Errorf("got %v, want ErrDocker, Canceled and its text", err)
	}
}

// awaitFile waits until a file is there.
func awaitFile(t *testing.T, path string) {
	t.Helper()

	for limit := time.Now().Add(waitLimit); time.Now().Before(limit); {
		_, err := os.Stat(path)
		if err == nil {
			return
		}

		time.Sleep(pushEvery)
	}

	t.Fatalf("%s not written", path)
}

func TestStation_reboot(t *testing.T) {
	t.Parallel()

	docker, stations := inside(t)
	vevse, _ := started(t, docker)

	err := vevse.Reboot(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got := len(stations.Runtime.Stopped()); got != one {
		t.Errorf("EVerest stopped %d times, want 1", got)
	}

	if slices.Contains(docker.commands(), cmdRemove) {
		t.Error("the reboot removed the container")
	}
}

func TestStation_messages(t *testing.T) {
	t.Parallel()

	docker, stations := inside(t)
	vevse, _ := started(t, docker)

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	messages, err := vevse.Messages(ctx)
	if err != nil {
		t.Fatal(err)
	}

	err = stations.LogMessage(stationID, "boot1",
		"2026-12-21T12:00:00Z: CentralSystem>ChargePoint  Response",
		`[3, "h1", {}]`)
	if err != nil {
		t.Fatal(err)
	}

	got := <-messages
	if got.Sent || got.Text != `[3,"h1",{}]` || got.Time.IsZero() {
		t.Errorf("got %+v", got)
	}

	err = vevse.Stop(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if _, open := <-messages; open {
		t.Error("the channel stays open after Stop")
	}
}
