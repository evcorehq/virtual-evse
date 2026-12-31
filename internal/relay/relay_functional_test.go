//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package relay_test

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/internal/relay"
)

const (
	limit = 5 * time.Second
	hello = "hello\n"
	// oneRead is what a test reads at most.
	oneRead = 1
	// port is the group of the port in the name of the proxy.
	port    = 1
	network = "tcp"
	// deadCSMS has nobody who listens.
	deadCSMS = "127.0.0.1:1"

	theCSMS    = "the CSMS"
	theStation = "the station"
)

// serveCSMS serves a CSMS and returns its address. It passes on each
// connection that it gets.
func serveCSMS(t *testing.T) (string, <-chan net.Conn) {
	t.Helper()

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), network, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	got := make(chan net.Conn)

	go accept(t, listener, got)

	return listener.Addr().String(), got
}

// accept passes on the connections of a listener until the test is over.
func accept(t *testing.T, listener net.Listener, got chan<- net.Conn) {
	t.Helper()

	defer close(got)

	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		t.Cleanup(func() { _ = conn.Close() })

		_ = conn.SetDeadline(time.Now().Add(limit)) // a read reports it

		select {
		case got <- conn:
		case <-t.Context().Done():
		}
	}
}

func startRelay(t *testing.T) *relay.Relay {
	t.Helper()

	started, err := relay.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(started.Close)

	return started
}

// connection is the connection of a station.
type connection struct {
	net.Conn

	reader *bufio.Reader
}

// addressOf returns the address of the relay, as libwebsockets 5.0.0 finds
// it: it takes the port after the first colon, and the whole text is a name
// of this host.
func addressOf(t *testing.T, started *relay.Relay) string {
	t.Helper()

	proxy := started.Env()[relay.EnvProxy]

	parts := regexp.MustCompile(
		`^localhost:(\d+)\.localhost$`).FindStringSubmatch(proxy)
	if parts == nil {
		t.Fatalf("the proxy is %q", proxy)
	}

	return net.JoinHostPort("127.0.0.1", parts[port])
}

// connect asks the relay for a connection to a CSMS. It returns the error
// that the relay answers.
func connect(
	t *testing.T, started *relay.Relay, method, csms string,
) (*connection, error) {
	t.Helper()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), network,
		addressOf(t, started))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	_ = conn.SetDeadline(time.Now().Add(limit)) // a later read reports it

	opened := &connection{Conn: conn, reader: bufio.NewReader(conn)}

	_, _ = io.WriteString(conn, method+" "+csms+" HTTP/1.1\r\nHost: localhost"+
		"\r\nUser-agent: lws\r\n\r\n") // the answer tells

	answer, err := http.ReadResponse(opened.reader,
		&http.Request{Method: method}) //nolint:exhaustruct_v5 // no more
	if err != nil {
		t.Fatal(err)
	}

	_ = answer.Body.Close() // it has none

	if answer.StatusCode != http.StatusOK {
		return opened, errors.New(answer.Status) //nolint:err113 // a test
	}

	return opened, nil
}

func open(
	t *testing.T, started *relay.Relay, csms string,
) *connection {
	t.Helper()

	opened, err := connect(t, started, http.MethodConnect, csms)
	if err != nil {
		t.Fatal(err)
	}

	return opened
}

// expectLine checks what arrives.
func expectLine(t *testing.T, where string, from io.Reader) {
	t.Helper()

	got := make([]byte, len(hello))

	_, err := io.ReadFull(from, got)
	if err != nil || string(got) != hello {
		t.Errorf("%s got %q, %v", where, got, err)
	}
}

// expectEnd checks that a connection has ended, and without a TCP reset for
// the station.
func expectEnd(t *testing.T, where string, from io.Reader) {
	t.Helper()

	_, err := from.Read(make([]byte, oneRead))
	if !errors.Is(err, io.EOF) {
		t.Errorf("%s: got %v, want the end", where, err)
	}
}

func TestRelay_passesOn(t *testing.T) {
	t.Parallel()

	csms, got := serveCSMS(t)
	station := open(t, startRelay(t), csms)
	inside := <-got

	_, _ = io.WriteString(station, hello) // the other side tells

	expectLine(t, theCSMS, inside)

	_, _ = io.WriteString(inside, hello) // see above

	expectLine(t, theStation, station.reader)
}

// The relay has no certificate: the station checks the one of the CSMS.
func TestRelay_tls(t *testing.T) {
	t.Parallel()

	csms := httptest.NewTLSServer(http.NotFoundHandler())
	defer csms.Close()

	roots := x509.NewCertPool()
	roots.AddCert(csms.Certificate())

	started := startRelay(t)
	started.Degrade(bad(delay, nothing, nothing)) // it works too

	station := open(t, started, csms.Listener.Addr().String())

	//nolint:exhaustruct_v5 // the defaults of crypto/tls
	secured := tls.Client(station.Conn, &tls.Config{
		RootCAs: roots, ServerName: "example.com",
		MinVersion: tls.VersionTLS12,
	})

	err := secured.HandshakeContext(t.Context())
	if err != nil {
		t.Error(err)
	}
}

func TestRelay_down(t *testing.T) {
	t.Parallel()

	csms, got := serveCSMS(t)
	started := startRelay(t)
	station := open(t, started, csms)
	inside := <-got

	started.Down()
	started.Down() // twice is fine

	// What the station still sends goes nowhere, and makes no TCP reset.
	_, err := io.WriteString(station, hello)
	if err != nil {
		t.Error(err)
	}

	expectEnd(t, "the open connection", station.reader)

	_, err = inside.Read(make([]byte, oneRead))
	if err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("the CSMS: got %v, want the end", err)
	}

	refused, err := connect(t, started, http.MethodConnect, csms)
	if err == nil || err.Error() != "503 Service Unavailable" {
		t.Errorf("a new connection: got %v, want 503", err)
	}

	expectEnd(t, "a new connection", refused.reader)

	started.Up()
	open(t, started, csms)
}

// A CSMS that does not answer gives the station an answer and an end.
func TestRelay_noCSMS(t *testing.T) {
	t.Parallel()

	refused, err := connect(t, startRelay(t), http.MethodConnect, deadCSMS)
	if err == nil || err.Error() != "502 Bad Gateway" {
		t.Errorf("got %v, want 502", err)
	}

	expectEnd(t, "after the answer", refused.reader)
}

// The relay is for the WebSocket connection of the station only.
func TestRelay_otherMethod(t *testing.T) {
	t.Parallel()

	_, err := connect(t, startRelay(t), http.MethodGet, "/")
	if err == nil || err.Error() != "405 Method Not Allowed" {
		t.Errorf("got %v, want 405", err)
	}
}

// The relay lets go of the CSMS when the station goes away, also when the
// CSMS does nothing. A station that connects again and again would use up its
// files.
func TestRelay_stationLeaves(t *testing.T) {
	t.Parallel()

	csms, got := serveCSMS(t)
	station := open(t, startRelay(t), csms)
	inside := <-got

	_ = station.Close() // the station goes away

	expectEnd(t, theCSMS, inside)
}

// A CSMS that closes its side still gets what the station sends.
func TestRelay_halfClosed(t *testing.T) {
	t.Parallel()

	csms, got := serveCSMS(t)
	station := open(t, startRelay(t), csms)
	inside := <-got

	half, isTCP := inside.(*net.TCPConn)
	if !isTCP {
		t.Fatal("no TCP connection")
	}

	_ = half.CloseWrite() // the station sees it

	expectEnd(t, theStation, station.reader)

	_, _ = io.WriteString(station, hello) // the CSMS tells

	expectLine(t, theCSMS, inside)
}

func TestRelay_close(t *testing.T) {
	t.Parallel()

	csms, _ := serveCSMS(t)
	started := startRelay(t)
	station := open(t, started, csms)
	address := addressOf(t, started)

	started.Close()

	expectEnd(t, theStation, station.reader)

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), network, address)
	if err == nil {
		_ = conn.Close() // it should not be there

		t.Error("the relay still listens")
	}
}
