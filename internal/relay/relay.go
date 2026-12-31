// SPDX-License-Identifier: MIT

// Package relay stands between a station and its CSMS, so that vevse can
// cut the connection between them (ADR 0007).
//
// A [Relay] is an HTTP reverse proxy on the loopback of this host. It
// passes the WebSocket handshake on, as the station would send it to the
// CSMS itself, and then copies the bytes both ways, unchanged. While the
// network is down it drops every connection without a WebSocket close, as a
// lost network does. The station sees an end and not a silence, so it starts
// to reconnect at once.
//
// A new connection ends only after its handshake request arrived. An earlier
// close gives the station a TCP reset, and an EVerest station that gets one
// at that moment can stop for ever (docs/upstream.md).
package relay

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ErrTLS means that the URL of the CSMS needs TLS. The station checks the
// certificate of the CSMS, and the relay has none.
var ErrTLS = errors.New("relay: needs a ws:// URL")

// ErrAddress means that the file of the relay holds no loopback address. A
// station that never booted can start again without the file.
var ErrAddress = errors.New("relay: the file holds no loopback address")

const (
	network       = "tcp"
	anyPort       = "127.0.0.1:0"
	noPort        = 0
	schemeWS      = "ws"
	schemeHTTP    = "http"
	headerOrigin  = "Origin"
	headerTimeout = 30 * time.Second
	fileMode      = 0o600
	dirMode       = 0o700
	wrap          = "relay: %w"
)

// Relay passes the connections of one station on to its CSMS. Make one with
// [Start].
type Relay struct {
	server   *http.Server
	listener net.Listener
	gate     *gate
	url      string
}

// Start starts a relay to csmsURL. A station with a new address forgets what
// its CSMS configured. So the relay keeps its address in the file path, and
// uses it again when the file is there.
func Start(ctx context.Context, csmsURL, path string) (*Relay, error) {
	target, err := url.Parse(csmsURL)
	if err != nil {
		return nil, fmt.Errorf(wrap, err)
	}

	if target.Scheme != schemeWS {
		return nil, fmt.Errorf("%w: %s", ErrTLS, csmsURL)
	}

	listener, err := listen(ctx, path)
	if err != nil {
		return nil, err
	}

	own := *target
	own.Host = listener.Addr().String()
	target.Scheme = schemeHTTP

	pass := &gate{
		Handler: proxy(own.Host, target), mu: sync.Mutex{}, isDown: false,
		open: map[net.Conn]struct{}{},
	}

	started := &Relay{
		gate:     pass,
		listener: listener,
		//nolint:exhaustruct_v5 // the defaults of net/http
		server: &http.Server{
			Handler:           pass,
			ReadHeaderTimeout: headerTimeout,
			ErrorLog:          log.New(io.Discard, "", log.LstdFlags),
			ConnContext:       withConn,
		},
		url: own.String(),
	}

	// So no connection stays after an answer that opens no WebSocket: the
	// gate knows a connection only during its request.
	started.server.SetKeepAlivesEnabled(false)

	go func() { _ = started.server.Serve(listener) }() // until Close

	return started, nil
}

// URL returns the URL of the CSMS as the station must see it.
func (r *Relay) URL() string { return r.url }

// Down cuts the network: it ends every connection and refuses new ones.
func (r *Relay) Down() { r.gate.shut() }

// Up brings the network back.
func (r *Relay) Up() { r.gate.reopen() }

// Close ends every connection and the relay.
func (r *Relay) Close() {
	_ = r.server.Close()
	// The server does not know the listener yet right after Start.
	_ = r.listener.Close() // closed already, in any other case
	// The server does not know the WebSocket connections any more.
	r.gate.shut()
}

// listen opens the address in the file, or a free port that it writes there.
func listen(ctx context.Context, path string) (net.Listener, error) {
	var config net.ListenConfig

	address, err := savedAddress(path)
	if err != nil {
		return nil, err
	}

	if address != "" {
		listener, err := config.Listen(ctx, network, address)
		if err != nil {
			return nil, fmt.Errorf(wrap, err)
		}

		return listener, nil
	}

	listener, err := config.Listen(ctx, network, anyPort)
	if err != nil {
		return nil, fmt.Errorf(wrap, err)
	}

	err = save(path, listener.Addr().String())
	if err != nil {
		_ = listener.Close() // the write error is reported

		return nil, err
	}

	return listener, nil
}

// savedAddress returns the address in the file, or "" when there is no
// file. Any other text than a loopback address with its port is an error:
// net.Listen would open an empty one on every interface.
func savedAddress(path string) (string, error) {
	saved, err := os.ReadFile(path) //nolint:gosec // the station's folder
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf(wrap, err)
	}

	address, err := netip.ParseAddrPort(strings.TrimSpace(string(saved)))
	if err != nil || !address.Addr().IsLoopback() || address.Port() == noPort {
		return "", fmt.Errorf("%w: %s", ErrAddress, path)
	}

	return address.String(), nil
}

// save writes the address. A crash leaves the whole file or none.
func save(path, address string) error {
	part := path + ".part"

	err := errors.Join(os.MkdirAll(filepath.Dir(path), dirMode),
		writeSynced(part, address+"\n"))
	if err == nil {
		err = os.Rename(part, path)
	}

	if err != nil {
		return fmt.Errorf(wrap, err)
	}

	return nil
}

// writeSynced writes a file and waits until the disk has it, so that a
// rename after it never shows an empty file.
func writeSynced(path, text string) error {
	//nolint:gosec // the station's folder
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC,
		fileMode)
	if err != nil {
		return err //nolint:wrapcheck // the caller wraps it
	}

	_, err = file.WriteString(text)

	return errors.Join(err, file.Sync(), file.Close())
}

// proxy passes a request on. A CSMS that does not answer gives the station
// an HTTP 502.
func proxy(own string, target *url.URL) *httputil.ReverseProxy {
	names := renamer(own, target)

	//nolint:exhaustruct_v5 // the defaults of net/http
	return &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.Out.URL.Scheme = target.Scheme
			request.Out.URL.Host = target.Host
			request.Out.Host = names.Replace(request.In.Host)

			// A CSMS can refuse an Origin that is not its Host.
			if origin := request.In.Header.Get(headerOrigin); origin != "" {
				request.Out.Header.Set(headerOrigin, names.Replace(origin))
			}
		},
		// No HTTP proxy: a station has none either.
		Transport: &http.Transport{
			Proxy: nil, ResponseHeaderTimeout: headerTimeout,
			DisableCompression: true,
			// Each station connection has its own one to the CSMS, so no
			// other request can use it again.
			DisableKeepAlives: true,
		},
		ErrorLog: log.New(io.Discard, "", log.LstdFlags),
	}
}

// renamer puts the CSMS in the place of the relay in Host and Origin. EVerest
// writes both without the port.
func renamer(own string, target *url.URL) *strings.Replacer {
	ownName, _, _ := strings.Cut(own, ":")

	return strings.NewReplacer(own, target.Host, ownName,
		strings.TrimSuffix(target.Host, ":"+target.Port()))
}

// connKey is the key of the connection in the context of its requests.
type connKey struct{}

func withConn(ctx context.Context, conn net.Conn) context.Context {
	return context.WithValue(ctx, connKey{}, conn)
}

// gate passes requests on while the network is up. It knows their
// connections and can drop them.
type gate struct {
	http.Handler

	mu     sync.Mutex
	isDown bool
	open   map[net.Conn]struct{}
}

// ServeHTTP passes the request on, and returns when its connection ends. Then
// the connection to the CSMS ends too, whether the CSMS reacts or not.
func (g *gate) ServeHTTP(
	writer http.ResponseWriter, request *http.Request,
) {
	conn, isKnown := request.Context().Value(connKey{}).(net.Conn)
	if !isKnown || !g.keep(conn) {
		panic(http.ErrAbortHandler) // net/http drops the connection
	}
	defer g.forget(conn)

	ctx, cancel := context.WithCancel(request.Context())
	defer cancel()

	g.Handler.ServeHTTP(&stationWriter{
		ResponseWriter: writer, end: cancel,
	}, request.WithContext(ctx))
}

// stationWriter gives the proxy a connection that tells its end.
type stationWriter struct {
	http.ResponseWriter

	end context.CancelFunc
}

// Unwrap gives [http.ResponseController] the methods that stationWriter lacks,
// such as Flush.
func (w *stationWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// Hijack takes the connection over for a WebSocket.
func (w *stationWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, both, err := http.NewResponseController(w.ResponseWriter).Hijack()

	//nolint:wrapcheck // the proxy reports it
	return &stationConn{Conn: conn, end: w.end}, both, err
}

// stationConn is the connection of a station. The proxy would only close the
// sending side to the CSMS when the station goes away, and then wait for the
// CSMS. When a network is gone, a CSMS does not react.
type stationConn struct {
	net.Conn

	end context.CancelFunc
}

// Read reads from the station.
func (c *stationConn) Read(data []byte) (int, error) {
	count, err := c.Conn.Read(data)
	if err != nil {
		c.end()
	}

	return count, err //nolint:wrapcheck // the proxy looks for io.EOF
}

// CloseWrite ends only what the CSMS sends: the proxy calls it when the CSMS
// has closed its side.
func (c *stationConn) CloseWrite() error {
	half, isHalf := c.Conn.(interface{ CloseWrite() error })
	if !isHalf {
		return c.Close() //nolint:wrapcheck // the proxy reports it
	}

	return half.CloseWrite() //nolint:wrapcheck // the proxy reports it
}

func (g *gate) keep(conn net.Conn) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	if !g.isDown {
		g.open[conn] = struct{}{}
	}

	return !g.isDown
}

func (g *gate) forget(conn net.Conn) {
	g.mu.Lock()
	defer g.mu.Unlock()

	delete(g.open, conn)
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

	for conn := range g.open {
		_ = conn.Close() // it is gone in any case
	}

	clear(g.open)
}
