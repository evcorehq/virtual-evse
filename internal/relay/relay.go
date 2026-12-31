// SPDX-License-Identifier: MIT

// Package relay stands between a station and its CSMS, so that vevse can
// cut or degrade the connection between them (ADR 0022 and 0025).
//
// A [Relay] is an HTTP proxy on the loopback of this host. EVerest opens its
// connection with the method CONNECT, because its environment names the relay
// ([Relay.Env]). The relay then copies the bytes both ways, unchanged. So it
// works with ws and with wss, the station itself checks the certificate of
// the CSMS, and the OCPP settings of the station have the real address.
//
// While the network is down the relay ends every connection without a
// WebSocket close, as a lost network does, and refuses new ones. The station
// sees an end and not a silence, so it starts to reconnect at once.
// [Conditions] describe a network that is slow, breaks again and again, or
// lets nothing through.
//
// The station never gets a TCP reset. An EVerest station that gets one right
// after its WebSocket handshake can stop for ever (docs/upstream.md).
package relay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

var errDown = errors.New("the network is down")

const (
	network = "tcp"
	anyPort = "127.0.0.1:0"
	// loopback6 is the other address of the name in Env.
	loopback6 = "::1"
	// dialLimit bounds the connection to the CSMS and the request of the
	// station.
	dialLimit = 30 * time.Second
	// drainLimit is how long the relay reads what the station still sends
	// after the end of its connection to the CSMS.
	drainLimit = 5 * time.Second
	wrap       = "relay: %w"
	// refusal answers a station whose network goes down as it connects.
	refusal = "HTTP/1.1 503 Service Unavailable\r\n" +
		"Content-Length: 0\r\nConnection: close\r\n\r\n"
)

// EnvProxy is the environment variable from which libwebsockets, the
// WebSocket client of EVerest, takes its HTTP proxy.
const EnvProxy = "http_proxy"

// Relay passes the connections of one station on to its CSMS. Make one with
// [Start].
type Relay struct {
	server *http.Server
	gate   *gate
	line   *line
	port   int
}

// Start starts a relay on a free port.
func Start(ctx context.Context) (*Relay, error) {
	var config net.ListenConfig

	listener, err := config.Listen(ctx, network, anyPort)
	if err != nil {
		return nil, fmt.Errorf(wrap, err)
	}

	address, isTCP := listener.Addr().(*net.TCPAddr)
	if !isTCP { // it is one by its network
		return nil, fmt.Errorf(wrap, net.UnknownNetworkError(network))
	}

	way := newLine()
	pass := newGate(way)
	started := &Relay{
		gate: pass, line: way, port: address.Port,
		//nolint:exhaustruct_v5 // the defaults of net/http
		server: &http.Server{
			Handler:           pass,
			ReadHeaderTimeout: dialLimit,
			ErrorLog:          log.New(io.Discard, "", log.LstdFlags),
		},
	}

	listeners := []net.Listener{listener}

	// The name in Env can have this address too. A host without IPv6 has no
	// use for it.
	other, err := config.Listen(ctx, network,
		net.JoinHostPort(loopback6, strconv.Itoa(address.Port)))
	if err == nil {
		listeners = append(listeners, other)
	}

	for _, one := range listeners {
		go func() {
			_ = started.server.Serve(one) // until Close
			_ = one.Close()               // Serve can come after Close
		}()
	}

	return started, nil
}

// Env returns the environment that makes EVerest use the relay.
//
// libwebsockets 5.0.0 reads HOST:PORT there and then looks up the whole text
// as the name of the host (docs/upstream.md). So the text is a name below
// .localhost, which is this host (RFC 6761, section 6.3). A libwebsockets
// that reads it right gets localhost and the same port.
func (r *Relay) Env() map[string]string {
	return map[string]string{
		EnvProxy: fmt.Sprintf("localhost:%d.localhost", r.port),
	}
}

// Down cuts the network: it ends every connection and refuses new ones.
func (r *Relay) Down() {
	r.gate.shut()
	r.line.set(good())
}

// Up brings the network back, without a problem.
func (r *Relay) Up() { r.Degrade(good()) }

// State returns the conditions of the network, and whether it is down.
func (r *Relay) State() (Conditions, bool) {
	now, _ := r.line.look()

	return now, r.gate.isShut()
}

// Close ends every connection and the relay.
func (r *Relay) Close() {
	_ = r.server.Close() // it has only connections without a CSMS
	// The server does not know the connections to the CSMS.
	r.Down()
}

// gate connects a station to its CSMS while the network is up. It knows the
// connections and can end them.
type gate struct {
	mu     sync.Mutex
	isDown bool
	// cuts counts them. A connection that a cut met half made is refused.
	cuts int
	// open has the connection of the station by that to the CSMS.
	open map[net.Conn]*slowConn
	line *line
}

func newGate(way *line) *gate {
	var cuts int // none yet

	return &gate{
		mu: sync.Mutex{}, isDown: false, cuts: cuts,
		open: map[net.Conn]*slowConn{}, line: way,
	}
}

// ServeHTTP answers the CONNECT request of a station, and returns when its
// connection ends.
func (g *gate) ServeHTTP(
	writer http.ResponseWriter, request *http.Request,
) {
	writer.Header().Set("Connection", "close") // of an answer without a CSMS

	if request.Method != http.MethodConnect {
		writer.WriteHeader(http.StatusMethodNotAllowed)

		return
	}

	cuts := g.count()

	const noBody = 0

	if g.line.carry(request.Context(), noBody) != nil {
		return // the station is gone
	}

	csms, err := g.dial(request)
	if errors.Is(err, errDown) {
		writer.WriteHeader(http.StatusServiceUnavailable)

		return
	}

	if err != nil {
		writer.WriteHeader(http.StatusBadGateway)

		return
	}

	defer func() { _ = csms.Close() }() // closed already, in most cases

	conn, both, err := http.NewResponseController(writer).Hijack()
	if err != nil {
		return // net/http always can
	}
	defer func() { _ = conn.Close() }() // the bytes are through

	ctx, end := context.WithCancel(context.Background())
	defer end()

	station := &slowConn{Conn: conn, line: g.line, ctx: ctx, end: end}

	if !g.keep(csms, station, cuts) {
		_, _ = io.WriteString(conn, refusal) // the station tries again anyway

		return
	}
	defer g.forget(csms)

	_, err = io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\n")
	if err != nil {
		return // the station is gone
	}

	pass(station, both, csms)
}

// dial connects to the CSMS that the request names, unless the network is
// down.
func (g *gate) dial(request *http.Request) (net.Conn, error) {
	if g.isShut() {
		return nil, fmt.Errorf(wrap, errDown)
	}

	dialer := net.Dialer{Timeout: dialLimit} //nolint:exhaustruct_v5 // defaults

	conn, err := dialer.DialContext(request.Context(), network, request.Host)
	if err != nil {
		return nil, fmt.Errorf(wrap, err)
	}

	return conn, nil
}

// pass copies the bytes both ways until both sides have ended. from has what
// the station sends.
func pass(station *slowConn, from io.Reader, csms net.Conn) {
	var sending sync.WaitGroup

	sending.Go(func() {
		// Either side can end it.
		_, _ = io.Copy(csms, &slowReader{from: from, station: station})
		// The station is gone, or the CSMS is. A CSMS does not react to a
		// half that is gone, so end both.
		_ = csms.Close()
		// Bytes that nobody has read would make a TCP reset of the end.
		_, _ = io.Copy(io.Discard, from)
	})

	_, _ = io.Copy(station, csms) // see above

	_ = station.arrive(none) // the end needs its time too

	if half, isHalf := station.Conn.(interface{ CloseWrite() error }); isHalf {
		_ = half.CloseWrite() // the station is gone already, or sees the end
	}

	_ = station.SetReadDeadline(time.Now().Add(drainLimit)) // Copy sees it

	sending.Wait()
}

// keep takes a new connection, unless the network is down, or was since cuts.
func (g *gate) keep(csms net.Conn, station *slowConn, cuts int) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.isDown || g.cuts != cuts {
		return false
	}

	g.open[csms] = station

	return true
}

func (g *gate) count() int {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.cuts
}

func (g *gate) forget(csms net.Conn) {
	g.mu.Lock()
	defer g.mu.Unlock()

	delete(g.open, csms)
}

func (g *gate) isShut() bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.isDown
}

func (g *gate) reopen() {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.isDown = false
}

func (g *gate) shut() {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.isDown = true
	g.breakAll()
}

func (g *gate) cut() {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.breakAll()
}

// breakAll ends the connections to the CSMS. That of the station ends with
// it, also when the station does not read what waits for it. The caller holds
// mu.
func (g *gate) breakAll() {
	g.cuts++

	for csms, station := range g.open {
		station.end() // what is on the way gets lost

		_ = csms.Close() // it is gone in any case
		_ = station.SetWriteDeadline(time.Now())
	}

	clear(g.open)
}
