//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package relay_test

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/internal/relay"
)

const (
	limit = 5 * time.Second
	// oneRequest is what a test reads at most.
	oneRequest = 1
	hello      = "hello\n"
	// tooLong is more than a file name can have.
	tooLong     = 300
	addressFile = "address"
	// csmsName is the name of the CSMS in its URL. Its Host and Origin
	// must arrive as this name, also without the port.
	csmsName = "localhost"
)

// serveCSMS serves a CSMS that echoes each line after the handshake, and
// passes on each request that it got. It returns its URL.
func serveCSMS(t *testing.T) (string, <-chan *http.Request) {
	t.Helper()

	got := make(chan *http.Request, oneRequest)
	csms := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			got <- request

			writer.Header().Set("Connection", "Upgrade")
			writer.Header().Set("Upgrade", "websocket")
			writer.WriteHeader(http.StatusSwitchingProtocols)

			conn, both, err := http.NewResponseController(writer).Hijack()
			if err != nil {
				t.Error(err)

				return
			}
			defer func() { _ = conn.Close() }()

			_, _ = io.Copy(conn, both) // until the relay closes it
		}))
	t.Cleanup(csms.Close)

	_, port, err := net.SplitHostPort(csms.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	return "ws://" + csmsName + ":" + port + "/ocpp/", got
}

func startRelay(t *testing.T, csmsURL, path string) *relay.Relay {
	t.Helper()

	started, err := relay.Start(t.Context(), csmsURL, path)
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

// connect sends the handshake as EVerest does: without the port in Host
// and Origin. It returns the error of the handshake.
func connect(t *testing.T, to string) (*connection, error) {
	t.Helper()

	target, err := url.Parse(to)
	if err != nil {
		t.Fatal(err)
	}

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "tcp", target.Host)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	_ = conn.SetDeadline(time.Now().Add(limit)) // a later read reports it

	_, _ = conn.Write([]byte("GET " + target.Path + "cp001 HTTP/1.1\r\n" +
		"Host: " + target.Hostname() + "\r\n" +
		"Origin: http://" + target.Hostname() + "\r\n" +
		"Upgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Authorization: Basic Y3AwMDE6c2VjcmV0\r\n" +
		"Sec-WebSocket-Protocol: ocpp1.6\r\n\r\n"))

	opened := &connection{Conn: conn, reader: bufio.NewReader(conn)}

	answer, err := http.ReadResponse(opened.reader, nil)
	if err != nil {
		return nil, err //nolint:wrapcheck // the test reads it
	}

	_ = answer.Body.Close() // it has none

	if answer.StatusCode != http.StatusSwitchingProtocols {
		return nil, errors.New(answer.Status) //nolint:err113 // see above
	}

	return opened, nil
}

// echo sends a line and reads it back.
func (c *connection) echo() error {
	_, err := c.Write([]byte(hello))
	if err != nil {
		return err //nolint:wrapcheck // the test reads it
	}

	line, err := c.reader.ReadString('\n')
	if err == nil && line != hello {
		return errors.New(line) //nolint:err113 // the test reads it
	}

	return err //nolint:wrapcheck // the test reads it
}

func TestRelay_passesOn(t *testing.T) {
	t.Parallel()

	csmsURL, got := serveCSMS(t)
	started := startRelay(t, csmsURL, filepath.Join(t.TempDir(), addressFile))

	conn, err := connect(t, started.URL())
	if err != nil {
		t.Fatal(err)
	}

	err = conn.echo()
	if err != nil {
		t.Error(err)
	}

	request := <-got
	if request.Host != csmsName || request.URL.Path != "/ocpp/cp001" {
		t.Errorf("CSMS got %s at %s", request.URL, request.Host)
	}

	for name, want := range map[string]string{
		"Origin":                 "http://" + csmsName,
		"Authorization":          "Basic Y3AwMDE6c2VjcmV0",
		"Sec-WebSocket-Protocol": "ocpp1.6",
		"X-Forwarded-For":        "",
		"User-Agent":             "",
	} {
		if value := request.Header.Get(name); value != want {
			t.Errorf("%s: got %q, want %q", name, value, want)
		}
	}
}

func TestRelay_down(t *testing.T) {
	t.Parallel()

	csmsURL, got := serveCSMS(t)
	started := startRelay(t, csmsURL, filepath.Join(t.TempDir(), addressFile))

	conn, err := connect(t, started.URL())
	if err != nil {
		t.Fatal(err)
	}

	<-got
	started.Down()
	started.Down() // twice is fine

	err = conn.echo()
	if err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("open connection: got %v, want its end", err)
	}

	_, err = connect(t, started.URL())
	if err == nil {
		t.Error("a new connection passes while the network is down")
	}

	started.Up()

	conn, err = connect(t, started.URL())
	if err != nil {
		t.Fatal(err)
	}

	err = conn.echo()
	if err != nil {
		t.Errorf("after the network came back: %v", err)
	}
}

func TestStart_sameAddress(t *testing.T) {
	t.Parallel()

	csmsURL, _ := serveCSMS(t)
	path := filepath.Join(t.TempDir(), "cp001", addressFile)

	first := startRelay(t, csmsURL, path)
	first.Close()

	second := startRelay(t, csmsURL, path)
	if first.URL() != second.URL() {
		t.Errorf("got %s, want the address %s again", second.URL(),
			first.URL())
	}

	_, err := relay.Start(t.Context(), csmsURL, path)
	if err == nil {
		t.Error("two relays have the same address")
	}
}

func TestStart_error(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), addressFile)

	_, err := relay.Start(t.Context(), "wss://localhost/", path)
	if !errors.Is(err, relay.ErrTLS) {
		t.Errorf("got %v, want ErrTLS", err)
	}

	_, err = relay.Start(t.Context(), "ws://localhost\x00/", path)
	if err == nil {
		t.Error("a URL that is not valid starts a relay")
	}

	_, err = relay.Start(t.Context(), "ws://localhost/",
		strings.Repeat("a", tooLong)+"/"+addressFile)
	if err == nil {
		t.Error("a folder that cannot be made starts a relay")
	}
}

func TestRelay_noCSMS(t *testing.T) {
	t.Parallel()

	started := startRelay(t, "ws://127.0.0.1:1/",
		filepath.Join(t.TempDir(), addressFile))

	_, err := connect(t, started.URL())
	if err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("got %v, want 502", err)
	}
}
