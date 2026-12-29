//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package relay

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// counted tells when a request has ended.
type counted struct {
	http.Handler

	ended chan struct{}
}

func (c *counted) ServeHTTP(
	writer http.ResponseWriter, request *http.Request,
) {
	c.Handler.ServeHTTP(writer, request)
	close(c.ended)
}

// serveDeaf serves a CSMS that opens WebSockets and then does nothing, not
// even when the station goes away.
func serveDeaf(t *testing.T) string {
	t.Helper()

	over := make(chan struct{})
	csms := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Connection", "Upgrade")
			writer.Header().Set("Upgrade", "websocket")
			writer.WriteHeader(http.StatusSwitchingProtocols)

			conn, _, err := http.NewResponseController(writer).Hijack()
			if err != nil {
				t.Error(err)

				return
			}

			<-over

			_ = conn.Close() // the test is over
		}))

	t.Cleanup(func() {
		close(over)
		csms.Close()
	})

	return "ws" + strings.TrimPrefix(csms.URL, "http") + "/"
}

// The relay lets go of the CSMS when the station goes away. A station that
// connects again and again would use up its files.
func TestGate_endsWithTheStation(t *testing.T) {
	t.Parallel()

	const limit = 5 * time.Second

	started, err := Start(t.Context(), serveDeaf(t),
		filepath.Join(t.TempDir(), "address"))
	if err != nil {
		t.Fatal(err)
	}

	defer started.Close()

	ended := make(chan struct{})

	started.gate.mu.Lock() // the gate locks it before it uses the handler
	started.gate.Handler = &counted{
		Handler: started.gate.Handler, ended: ended,
	}
	started.gate.mu.Unlock()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), network,
		started.listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	_, _ = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: localhost\r\n"+
		"Upgrade: websocket\r\nConnection: Upgrade\r\n\r\n")

	answer, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil || answer.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("got %+v, %v, want 101", answer, err)
	}

	_ = answer.Body.Close() // it has none
	_ = conn.Close()        // the station goes away

	select {
	case <-ended:
	case <-time.After(limit):
		t.Error("the connection to the CSMS stays open")
	}
}
