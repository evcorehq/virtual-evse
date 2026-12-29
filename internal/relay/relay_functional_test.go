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
	// pause is how long a test waits for something that must not happen.
	pause   = 50 * time.Millisecond
	oneFile = 1
	// oneRequest is what a test reads at most.
	oneRequest = 1
	hello      = "hello\n"
	// tooLong is more than a file name can have.
	tooLong     = 300
	addressFile = "address"
	addressMode = 0o600
	// csmsName is the name of the CSMS in its URL. Its Host and Origin
	// must arrive as this name, also without the port.
	csmsName = "localhost"
)

// serveCSMS serves a CSMS that echoes each line after the handshake, and
// passes on each request that it got. It returns its URL.
func serveCSMS(t *testing.T) (string, <-chan *http.Request) {
	t.Helper()

	return serveCSMSWith(t, func(conn net.Conn, both io.Reader) {
		_, _ = io.Copy(conn, both) // until the relay closes it
	})
}

// serveCSMSWith is serveCSMS with another use of the connection.
func serveCSMSWith(
	t *testing.T, use func(conn net.Conn, both io.Reader),
) (string, <-chan *http.Request) {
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

			use(conn, both)
		}))
	t.Cleanup(csms.Close)

	_, port, err := net.SplitHostPort(csms.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	return "ws://" + csmsName + ":" + port + "/ocpp/", got
}

// wsURL returns the WebSocket URL of a CSMS.
func wsURL(csms *httptest.Server) string {
	return "ws" + strings.TrimPrefix(csms.URL, "http") + "/"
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

// dial opens a connection to the relay, without a handshake.
func dial(t *testing.T, to string) *connection {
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

	return &connection{Conn: conn, reader: bufio.NewReader(conn)}
}

// connect opens a connection and does the handshake. It returns the error
// of the handshake.
func connect(t *testing.T, to string) (*connection, error) {
	t.Helper()

	opened := dial(t, to)

	return opened, opened.handshake()
}

// request sends the handshake as EVerest does: without the port in Host and
// Origin.
func (c *connection) request() {
	_, _ = c.Write([]byte("GET /ocpp/cp001 HTTP/1.1\r\n" +
		"Host: 127.0.0.1\r\nOrigin: http://127.0.0.1\r\n" +
		"Upgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Authorization: Basic Y3AwMDE6c2VjcmV0\r\n" +
		"Sec-WebSocket-Protocol: ocpp1.6\r\n\r\n"))
}

// handshake sends the handshake and reads the answer.
func (c *connection) handshake() error {
	c.request()

	answer, err := http.ReadResponse(c.reader, nil)
	if err != nil {
		return err //nolint:wrapcheck // the test reads it
	}

	_ = answer.Body.Close() // it has none

	if answer.StatusCode != http.StatusSwitchingProtocols {
		return errors.New(answer.Status) //nolint:err113 // see above
	}

	return nil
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

// A close before the request arrives is a TCP reset for the station, and
// EVerest can stop for ever at a reset of a new connection.
func TestRelay_downReadsTheRequest(t *testing.T) {
	t.Parallel()

	csmsURL, _ := serveCSMS(t)
	started := startRelay(t, csmsURL, filepath.Join(t.TempDir(), addressFile))

	early := dial(t, started.URL())

	started.Down()

	for name, conn := range map[string]*connection{
		"opened before the cut": early,
		"opened after the cut":  dial(t, started.URL()),
	} {
		_ = conn.SetReadDeadline(time.Now().Add(pause)) // the read reports it

		_, err := conn.Read(make([]byte, oneRequest))
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("%s: got %v before the request, want no end", name, err)
		}

		_ = conn.SetReadDeadline(time.Now().Add(limit)) // see above

		err = conn.handshake()
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("%s: got %v, want an end without a reset", name, err)
		}
	}
}

// A cut also ends a connection that waits for the answer of the CSMS.
func TestRelay_downDuringTheHandshake(t *testing.T) {
	t.Parallel()

	asked := make(chan struct{})
	csms := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, request *http.Request) {
			close(asked)
			<-request.Context().Done() // it never answers
		}))
	t.Cleanup(csms.Close)

	started := startRelay(t, wsURL(csms),
		filepath.Join(t.TempDir(), addressFile))

	go func() {
		<-asked
		started.Down()
	}()

	_, err := connect(t, started.URL())
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("got %v, want the end of the connection", err)
	}
}

// A CSMS that refuses the handshake keeps no connection.
func TestRelay_refused(t *testing.T) {
	t.Parallel()

	closed := make(chan struct{})
	csms := httptest.NewUnstartedServer(http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusUnauthorized)
		}))
	csms.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			close(closed) // there is only one connection
		}
	}

	csms.Start()
	t.Cleanup(csms.Close)

	started := startRelay(t, wsURL(csms),
		filepath.Join(t.TempDir(), addressFile))

	_, err := connect(t, started.URL())
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("got %v, want 401", err)
	}

	select {
	case <-closed:
	case <-time.After(limit):
		t.Error("the connection to the CSMS stays open")
	}
}

// A CSMS can answer in parts, also when it refuses the handshake.
func TestRelay_refusedInParts(t *testing.T) {
	t.Parallel()

	over := make(chan struct{})
	csms := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(writer, hello)
			_ = http.NewResponseController(writer).Flush() // the test sees it

			<-over // there is more to come
		}))

	t.Cleanup(csms.Close)
	t.Cleanup(func() { close(over) })

	started := startRelay(t, wsURL(csms),
		filepath.Join(t.TempDir(), addressFile))

	conn := dial(t, started.URL())
	conn.request()

	line, err := conn.reader.ReadString('\n')
	if !strings.Contains(line, "401") {
		t.Errorf("got %q, %v, want 401", line, err)
	}
}

// A CSMS that closes its side still gets what the station sends.
func TestRelay_halfClosed(t *testing.T) {
	t.Parallel()

	lines := make(chan string, oneRequest)
	target, _ := serveCSMSWith(t, func(conn net.Conn, both io.Reader) {
		defer close(lines)

		half, isTCP := conn.(*net.TCPConn)
		if !isTCP {
			t.Error("no TCP connection")

			return
		}

		_ = half.CloseWrite() // the station sees it

		line, _ := bufio.NewReader(both).ReadString('\n')
		lines <- line // empty on an error
	})
	started := startRelay(t, target, filepath.Join(t.TempDir(), addressFile))

	conn, err := connect(t, started.URL())
	if err != nil {
		t.Fatal(err)
	}

	_, err = conn.reader.ReadByte()
	if !errors.Is(err, io.EOF) {
		t.Errorf("got %v, want the end", err)
	}

	_, _ = conn.Write([]byte(hello)) // the CSMS reports it

	if line := <-lines; line != hello {
		t.Errorf("the CSMS got %q, want %q", line, hello)
	}
}

func TestStart_sameAddress(t *testing.T) {
	t.Parallel()

	csmsURL, _ := serveCSMS(t)
	path := filepath.Join(t.TempDir(), "cp001", addressFile)

	first := startRelay(t, csmsURL, path)
	first.Close()

	files, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(files) != oneFile {
		t.Errorf("got %v, %v, want only the file of the address", files, err)
	}

	second := startRelay(t, csmsURL, path)
	if first.URL() != second.URL() {
		t.Errorf("got %s, want the address %s again", second.URL(),
			first.URL())
	}

	_, err = relay.Start(t.Context(), csmsURL, path)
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

	conn, err := connect(t, started.URL())
	if err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("got %v, want 502", err)
	}

	_, err = conn.Read(make([]byte, oneRequest))
	if !errors.Is(err, io.EOF) {
		t.Errorf("after the answer: got %v, want the end", err)
	}
}

// The relay never listens outside this host, whatever the file holds.
func TestStart_savedAddress(t *testing.T) {
	t.Parallel()

	for _, saved := range []string{
		"", "nowhere", "127.0.0.1", "127.0.0.1:0", ":8180",
		"0.0.0.0:8180", "192.0.2.1:8180", "[::]:8180",
	} {
		path := filepath.Join(t.TempDir(), addressFile)

		err := os.WriteFile(path, []byte(saved+"\n"), addressMode)
		if err != nil {
			t.Fatal(err)
		}

		_, err = relay.Start(t.Context(), "ws://localhost/", path)
		if !errors.Is(err, relay.ErrAddress) {
			t.Errorf("%q: got %v, want ErrAddress", saved, err)
		}
	}
}
