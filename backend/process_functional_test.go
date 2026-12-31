//go:build unix && !unit && !integration

// SPDX-License-Identifier: MIT

package backend_test

import (
	"context"
	"errors"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/backend"
	"github.com/evcorehq/virtual-evse/render"
)

// The Process tests replace the broker and the EVerest manager with this
// test binary: run under the name "broker" it listens on the broker
// address, run as "manager" it writes its arguments to a file in its
// working directory. Both wait for SIGTERM (docs/testing.md section 1).

const (
	network     = "tcp"
	fakeBroker  = "broker"
	fakeManager = "manager"
	argsFile    = "manager-args"
	noBroker    = "no-broker"
	// termFile is what the fake manager writes after SIGTERM.
	termFile = "manager-ended"
	// envStubborn makes the fake manager ignore SIGTERM.
	envStubborn = "VEVSE_STUBBORN"
	envExits    = "VEVSE_TEST_EXITS"
	stationName = "cp003"
	argsMode    = 0o600
	exitOK      = 0
	exitFailed  = 1
	programArg  = 0
	firstArg    = 1
	oneSignal   = 1
	binMode     = 0o700
	waitLimit   = 10 * time.Second
	pollEvery   = 20 * time.Millisecond
)

func TestMain(m *testing.M) {
	switch filepath.Base(os.Args[programArg]) {
	case fakeBroker:
		os.Exit(runFakeBroker())
	case fakeManager:
		os.Exit(runFakeManager())
	default:
		m.Run()
	}
}

func runFakeBroker() int {
	var config net.ListenConfig

	listener, err := config.Listen(context.Background(), network,
		backend.BrokerAddress)
	if err != nil {
		return exitFailed
	}

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			_ = conn.Close() // the fake only accepts
		}
	}()

	<-onTerm()

	return exitOK
}

func runFakeManager() int {
	args := strings.Join(
		os.Args[firstArg:],
		" ",
	) + " " + os.Getenv(
		"VEVSE_TEST",
	)

	var terms <-chan os.Signal

	// The test can end the fake as soon as it sees argsFile.
	isStubborn := os.Getenv(envStubborn) != ""
	if isStubborn {
		signal.Ignore(syscall.SIGTERM)
	} else {
		terms = onTerm()
	}

	// argsFile is a constant name in the working directory.
	//nolint:gosec // see above
	err := os.WriteFile(argsFile, []byte(args), argsMode)
	if err != nil {
		return exitFailed
	}

	if os.Getenv(envExits) != "" {
		return exitOK
	}

	if isStubborn {
		time.Sleep(waitLimit) // Stop kills it much earlier
	}

	<-terms

	err = os.WriteFile(termFile, []byte("ended"), argsMode)
	if err != nil {
		return exitFailed
	}

	return exitOK
}

func onTerm() <-chan os.Signal {
	terms := make(chan os.Signal, oneSignal)
	signal.Notify(terms, syscall.SIGTERM)

	return terms
}

// fakes holds the fake EVerest prefix and the fake broker program.
type fakes struct {
	prefix string
	broker string
}

// fakePrefix links the test binary as <prefix>/bin/manager and as
// <prefix>/broker.
func fakePrefix(t *testing.T) fakes {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	prefix := t.TempDir()
	bin := filepath.Join(prefix, "bin")

	err = os.Mkdir(bin, binMode)
	if err != nil {
		t.Fatal(err)
	}

	broker := filepath.Join(prefix, fakeBroker)
	for _, link := range []string{filepath.Join(bin, fakeManager), broker} {
		err = os.Symlink(self, link)
		if err != nil {
			t.Fatal(err)
		}
	}

	return fakes{prefix: prefix, broker: broker}
}

func awaitFile(t *testing.T, path string) string {
	t.Helper()

	deadline := time.Now().Add(waitLimit)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)        //nolint:gosec // a test temp file
		if err == nil && string(data) != "" { // the fake creates it empty
			return string(data)
		}

		time.Sleep(pollEvery)
	}

	t.Fatalf("%s not written", path)

	return ""
}

// Not parallel: the broker address is fixed.
//
//nolint:paralleltest // see above
func TestProcess_startStop(t *testing.T) {
	fake := fakePrefix(t)
	prefix := fake.prefix
	dir := t.TempDir()
	process := &backend.Process{Prefix: prefix, Broker: fake.broker}

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	err := process.Start(ctx, backend.Station{
		Name:      stationName,
		ConfigDir: dir,
		Env:       map[string]string{"VEVSE_TEST": "env-ok"},
		OnExit:    nil,
		Links:     nil,
	})
	if err != nil {
		t.Fatal(err)
	}

	// A test that fails must not leave the broker to the next one.
	t.Cleanup(func() { _ = process.Stop(context.Background(), stationName) })

	got := awaitFile(t, filepath.Join(dir, argsFile))
	want := "--prefix " + prefix + " --config " +
		filepath.Join(dir, "config.yaml") + " env-ok"

	if got != want {
		t.Errorf("manager got %q, want %q", got, want)
	}

	// One station at a time, whatever its name: a second broker could not
	// bind the address and the second manager would join the first bus.
	err = process.Start(ctx, backend.Station{
		Name: "cp004", ConfigDir: t.TempDir(), Env: nil, OnExit: nil,
		Links: nil,
	})
	if !errors.Is(err, backend.ErrStationExists) {
		t.Errorf("second Start: got %v, want ErrStationExists", err)
	}

	err = process.Stop(ctx, "cp004")
	if !errors.Is(err, backend.ErrNoStation) {
		t.Errorf("Stop of another name: got %v, want ErrNoStation", err)
	}

	err = process.Stop(ctx, stationName)
	if err != nil {
		t.Fatal(err)
	}

	checkLogs(t, dir)

	_, err = os.Stat(filepath.Join(dir, termFile))
	if err != nil {
		t.Errorf("the manager could not end by itself: %v", err)
	}
}

// A Reset from the CSMS ends the manager, and the station must hear of it.
//
// Not parallel: the broker address is fixed.
//
//nolint:paralleltest // see above
func TestProcess_onExit(t *testing.T) {
	fake := fakePrefix(t)
	process := &backend.Process{Prefix: fake.prefix, Broker: fake.broker}
	exited := make(chan struct{})

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	err := process.Start(ctx, backend.Station{
		Name:      stationName,
		ConfigDir: t.TempDir(),
		Env:       map[string]string{envExits: "yes"},
		OnExit:    func() { close(exited) },
		Links:     nil,
	})
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-exited:
	case <-ctx.Done():
		t.Error("the manager ended, but OnExit was not called")
	}

	// The broker still runs, so the station needs its Stop.
	err = process.Stop(ctx, stationName)
	if err != nil {
		t.Fatal(err)
	}
}

// A broker that never listens holds up the start only until its context ends.
//
// Not parallel: the broker address is fixed.
//
//nolint:paralleltest // see above
func TestProcess_silentBroker(t *testing.T) {
	const script = "#!/bin/sh\nexec sleep 60\n"

	broker := filepath.Join(t.TempDir(), fakeBroker)

	err := os.WriteFile(broker, []byte(script), binMode)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), pollEvery)
	defer cancel()

	process := &backend.Process{Prefix: t.TempDir(), Broker: broker}
	begin := time.Now()

	err = process.Start(ctx, backend.Station{
		Name: stationName, ConfigDir: t.TempDir(), Env: nil, OnExit: nil,
		Links: nil,
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want DeadlineExceeded", err)
	}

	if took := time.Since(begin); took >= waitLimit {
		t.Errorf("Start took %s, want an end with its context", took)
	}
}

// EVerest would only log that it does not find its proxy.
func TestProcess_unknownProxy(t *testing.T) {
	t.Parallel()

	process := &backend.Process{Prefix: t.TempDir(), Broker: noBroker}

	err := process.Start(t.Context(), backend.Station{
		Name: stationName, ConfigDir: t.TempDir(),
		Env: map[string]string{"http_proxy": "no name"}, OnExit: nil,
		Links: nil,
	})
	if !errors.Is(err, backend.ErrProxyName) {
		t.Errorf("got %v, want ErrProxyName", err)
	}
}

// A station of OCPP 2.x needs its device model from the installation, before
// a program starts.
func TestProcess_deviceModel(t *testing.T) {
	t.Parallel()

	prefix := t.TempDir()
	base := filepath.Join(prefix,
		"share/everest/modules/OCPP201/component_config/custom")
	writeFile(
		t,
		filepath.Join(base, "EVSE_1.json"),
		`{"name":"EVSE","evse_id":1}`,
	)
	writeFile(t, filepath.Join(base, "Connector_1_1.json"),
		`{"name":"Connector","evse_id":1,"properties":{"ConnectorType":{`+
			`"variable_name":"ConnectorType","attributes":[{"value":""}]}}}`)

	dir := t.TempDir()
	written := filepath.Join(dir, render.ComponentConfigDir, "custom")
	old := filepath.Join(written, "EVSE_2.json")
	writeFile(t, old, "{}")
	writeFile(t, filepath.Join(dir, render.DeviceModelFile),
		`{"evses":1,"variables":{"Connector":{"ConnectorType":"cType2"}}}`)

	process := &backend.Process{
		Prefix: prefix, Broker: filepath.Join(prefix, noBroker),
	}
	station := backend.Station{
		Name: stationName, ConfigDir: dir, Env: nil, OnExit: nil,
		Links: nil,
	}

	err := process.Start(t.Context(), station)
	if err == nil || errors.Is(err, render.ErrDeviceModel) {
		t.Fatalf("Start: got %v, want an error of the broker", err)
	}

	connector := awaitFile(t, filepath.Join(written, "Connector_1_1.json"))
	if !strings.Contains(connector, `"cType2"`) {
		t.Errorf("Connector_1_1.json = %s", connector)
	}

	_, err = os.Stat(old)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("EVSE_2.json of the earlier profile: %v, want no file", err)
	}

	process.Prefix = t.TempDir()

	err = process.Start(t.Context(), station)
	if !errors.Is(err, render.ErrDeviceModel) {
		t.Errorf("no device model in the prefix: %v, want ErrDeviceModel", err)
	}
}

func writeFile(t *testing.T, name, content string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(name), binMode)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(name, []byte(content), argsMode)
	if err != nil {
		t.Fatal(err)
	}
}

func checkLogs(t *testing.T, dir string) {
	t.Helper()

	for _, log := range []string{backend.ManagerLog, backend.BrokerLog} {
		_, err := os.Stat(filepath.Join(dir, log))
		if err != nil {
			t.Errorf("no %s: %v", log, err)
		}
	}
}

// Not parallel: the last case binds the broker address.
//
//nolint:paralleltest // see above
func TestProcess_errors(t *testing.T) {
	ctx := t.Context()
	process := &backend.Process{Prefix: "", Broker: ""}

	invalid := []backend.Station{
		{
			Name: "", ConfigDir: t.TempDir(), Env: nil, OnExit: nil,
			Links: nil,
		},
		{
			Name: stationName, ConfigDir: "relative", Env: nil, OnExit: nil,
			Links: nil,
		},
	}
	for _, station := range invalid {
		err := process.Start(ctx, station)
		if !errors.Is(err, backend.ErrInvalidStation) {
			t.Errorf("%+v: got %v, want ErrInvalidStation", station, err)
		}
	}

	err := process.Stop(ctx, "unknown")
	if !errors.Is(err, backend.ErrNoStation) {
		t.Errorf("Stop: got %v, want ErrNoStation", err)
	}

	missing := &backend.Process{
		Prefix: t.TempDir(),
		Broker: filepath.Join(t.TempDir(), noBroker),
	}

	err = missing.Start(ctx, backend.Station{
		Name: stationName, ConfigDir: t.TempDir(), Env: nil, OnExit: nil,
		Links: nil,
	})
	if err == nil {
		t.Error("Start with no broker program: want an error")
	}
}

// Not parallel: the broker address is fixed.
//
//nolint:paralleltest // see above
func TestProcess_noManager(t *testing.T) {
	process := &backend.Process{
		Prefix: t.TempDir(),
		Broker: fakePrefix(t).broker,
	}

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	err := process.Start(ctx, backend.Station{
		Name: stationName, ConfigDir: t.TempDir(), Env: nil, OnExit: nil,
		Links: nil,
	})
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got %v, want ErrNotExist for the manager", err)
	}

	checkAddressIsFree(t)
}

// checkAddressIsFree checks that the broker is gone.
func checkAddressIsFree(t *testing.T) {
	t.Helper()

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), network, backend.BrokerAddress)
	if err != nil {
		t.Fatalf("broker still runs: %v", err)
	}

	_ = listener.Close() // only the bind mattered
}

// Stop kills a manager that ignores SIGTERM when its context ends.
//
// Not parallel: the broker address is fixed.
//
//nolint:paralleltest // see above
func TestProcess_stopKills(t *testing.T) {
	fake := fakePrefix(t)
	process := &backend.Process{Prefix: fake.prefix, Broker: fake.broker}
	dir := t.TempDir()

	err := process.Start(t.Context(), backend.Station{
		Name: stationName, ConfigDir: dir,
		Env:    map[string]string{envStubborn: "yes"},
		OnExit: nil,
		Links:  nil,
	})
	if err != nil {
		t.Fatal(err)
	}

	awaitFile(t, filepath.Join(dir, argsFile)) // it ignores SIGTERM now

	ctx, cancel := context.WithTimeout(t.Context(), pollEvery)
	defer cancel()

	begin := time.Now()

	err = process.Stop(ctx, stationName)
	if err != nil {
		t.Fatal(err)
	}

	if took := time.Since(begin); took >= waitLimit {
		t.Errorf("Stop took %s, want a kill when its context ends", took)
	}

	checkAddressIsFree(t)
}

// Not parallel: the broker address is fixed.
//
//nolint:paralleltest // see above
func TestProcess_foreignBroker(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	var config net.ListenConfig

	listener, err := config.Listen(ctx, network, backend.BrokerAddress)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }() // the test owns it

	fake := fakePrefix(t)
	process := &backend.Process{Prefix: fake.prefix, Broker: fake.broker}

	err = process.Start(ctx, backend.Station{
		Name: stationName, ConfigDir: t.TempDir(), Env: nil, OnExit: nil,
		Links: nil,
	})
	if !errors.Is(err, backend.ErrBrokerInUse) {
		t.Fatalf("got %v, want ErrBrokerInUse", err)
	}
}

// Not parallel: the broker address is fixed.
//
//nolint:paralleltest // see above
func TestProcess_brokerExits(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	process := &backend.Process{Prefix: t.TempDir(), Broker: "false"}

	err := process.Start(ctx, backend.Station{
		Name: stationName, ConfigDir: t.TempDir(), Env: nil, OnExit: nil,
		Links: nil,
	})
	if !errors.Is(err, backend.ErrBrokerInUse) {
		t.Fatalf("got %v, want ErrBrokerInUse", err)
	}
}
