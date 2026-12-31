//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package station_test

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/virtual-evse/backend"
	"github.com/evcorehq/virtual-evse/station"
)

// A slow reader gets every event, the oldest first.
func TestEvents_inOrder(t *testing.T) {
	t.Parallel()

	vevse, _, bus := started(t)

	slow, err := vevse.Events(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	names := []station.EventName{
		station.SessionStarted, station.Authorized,
		station.TransactionStarted, station.ChargingStarted,
	}
	for _, name := range names {
		bus.channel(eventsT) <- sessionEvent(t, evseModule1, string(name))
	}

	for _, want := range names {
		if got, _ := receive(t, slow); got.Name != want {
			t.Errorf("got %s, want %s", got.Name, want)
		}
	}
}

// The channel closes also when an event waits for its reader.
func TestEvents_endUnread(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(*station.Station,
		context.CancelFunc){
		"context": func(_ *station.Station, cancel context.CancelFunc) {
			cancel()
		},
		"stop": func(vevse *station.Station, _ context.CancelFunc) {
			_ = vevse.Stop(t.Context()) // TestStop checks it
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) { endUnread(t, end) })
		})
	}
}

func endUnread(
	t *testing.T, end func(*station.Station, context.CancelFunc),
) {
	t.Helper()

	vevse, _, bus := started(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	events, err := vevse.Events(ctx)
	if err != nil {
		t.Fatal(err)
	}

	bus.channel(eventsT) <- sessionEvent(t, evseModule1,
		string(station.Authorized))

	synctest.Wait() // the event waits now
	end(vevse, cancel)
	synctest.Wait()
	expectClosed(t, events)
}

// reaches says whether EVerest would reach the CSMS through its proxy.
func reaches(t *testing.T, env map[string]string, csms string) bool {
	t.Helper()

	_, proxy, _ := strings.Cut(env["http_proxy"], ":")
	port, _, _ := strings.Cut(proxy, ".")

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()

	_, _ = io.WriteString(conn, "CONNECT "+csms+" HTTP/1.1\r\nHost: "+csms+
		"\r\n\r\n") // the answer tells

	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}

	_ = resp.Body.Close() // it is empty

	return resp.StatusCode == http.StatusOK
}

// A cut connection stays cut over a reboot.
func TestNetwork_cutsTheConnection(t *testing.T) {
	t.Parallel()

	csms := httptest.NewServer(http.NotFoundHandler())
	defer csms.Close()

	runtime := newRuntime(nil)
	cfg := testConfig(t, runtime, nil)
	cfg.Dial = func(context.Context) (station.Bus, error) {
		return newFakeBus(readyModules()...), nil
	}
	cfg.Relay = true

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, step := range []struct {
		name    string
		do      func() error
		reaches bool
	}{
		{"start", func() error { return vevse.Start(t.Context()) }, true},
		{"network down", vevse.NetworkDown, false},
		{"reboot", func() error { return vevse.Reboot(t.Context()) }, false},
		{"network up", vevse.NetworkUp, true},
	} {
		err = step.do()
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}

		env := runtime.started[runtime.starts()-one].Env

		got := reaches(t, env, csms.Listener.Addr().String())
		if got != step.reaches {
			t.Errorf("after %s: reaches the CSMS: %t", step.name, got)
		}
	}

	err = vevse.Stop(t.Context())
	if err != nil {
		t.Error(err)
	}
}

// countingRuntime counts the times that two EVerests ran at once.
type countingRuntime struct {
	running, both atomic.Int32
}

func (r *countingRuntime) Start(
	context.Context, backend.Station,
) (<-chan struct{}, error) {
	if r.running.Add(one) > one {
		r.both.Add(one)
	}

	return nil, nil //nolint:nilnil // it never ends by itself
}

func (r *countingRuntime) Stop(context.Context, string) error {
	r.running.Add(-one)

	return nil
}

// callFor makes a call again and again. The station refuses most of them.
func callFor(
	t *testing.T, lasts time.Duration, call func(context.Context) error,
) {
	t.Helper()

	for end := time.Now().Add(lasts); time.Now().Before(end); {
		_ = call(t.Context())
	}
}

// Calls from everywhere never run two EVerests in one folder. A start that
// ends must not end the reboot after it.
func TestStation_oneEVerest(t *testing.T) {
	t.Parallel()

	const (
		lasts   = 500 * time.Millisecond
		callers = 4
	)

	runtime := &countingRuntime{
		running: atomic.Int32{}, both: atomic.Int32{},
	}
	cfg := testConfig(t, runtime, nil)
	cfg.Dial = func(context.Context) (station.Bus, error) {
		return newFakeBus(readyModules()...), nil
	}

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	var calls sync.WaitGroup

	for range callers {
		calls.Go(func() { callFor(t, lasts, vevse.Start) })
		calls.Go(func() { callFor(t, lasts, vevse.Reboot) })
		calls.Go(func() { callFor(t, lasts, vevse.Stop) })
	}

	calls.Wait()

	if got := runtime.both.Load(); got > first {
		t.Errorf("two EVerests ran at once, %d times", got)
	}

	_ = vevse.Stop(t.Context()) // it can be stopped already
}
