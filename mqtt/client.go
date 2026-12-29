// SPDX-License-Identifier: MIT

package mqtt

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// Errors of the client. They are wrapped, so test them with errors.Is.
var (
	// ErrRefused means the broker answered CONNECT with a non-zero return
	// code (MQTT 3.1.1 section 3.2.2.3).
	ErrRefused = errors.New("mqtt: connection refused by the broker")
	// ErrProtocol means the broker sent bytes that are not a valid MQTT
	// 3.1.1 packet, a packet over 1 MiB, or one the client did not expect.
	ErrProtocol = errors.New("mqtt: protocol error")
	// ErrClosed means the client is closed or its connection was lost.
	ErrClosed = errors.New("mqtt: client closed")
	// ErrSubscribeFailed means the broker refused a subscription (SUBACK
	// return code 0x80, MQTT 3.1.1 section 3.9.3).
	ErrSubscribeFailed = errors.New("mqtt: subscription refused")
)

// KeepAlive is the keep alive interval the client announces in CONNECT. It
// sends PINGREQ at half this interval (MQTT 3.1.1 section 3.1.2.10). A broker
// that sends nothing until the next one counts as lost.
const KeepAlive = 30 * time.Second

// subscriptionBuffer is the channel size of one subscription.
const subscriptionBuffer = 64

// pingsPerKeepAlive is how many PINGREQ the client sends per KeepAlive.
const pingsPerKeepAlive = 2

// pingEvery is the time between two PINGREQ. A broker that does not take a
// packet for as long is lost.
const pingEvery = KeepAlive / pingsPerKeepAlive

// The highest granted QoS in a SUBACK (MQTT 3.1.1 section 3.9.3).
const maxGrantedQoS = 2

// filtersPerSubscribe is the number of filters in each SUBSCRIBE the
// client sends, so the number of return codes in its SUBACK.
const filtersPerSubscribe = 1

// ackBuffer lets the read loop hand over a SUBACK without waiting.
const ackBuffer = 1

// firstCode is the index of the first return code in a SUBACK.
const firstCode = 0

// Message is one PUBLISH packet the broker delivered.
type Message struct {
	Topic   string
	Payload []byte
}

// subscription is one topic filter and the channel that receives its
// messages. gone closes when nobody will read them.
type subscription struct {
	filter string
	out    chan Message
	gone   chan struct{}
}

// Client is an MQTT 3.1.1 client with QoS 0 only: it publishes at most
// once and subscribes at QoS 0. That is all virtual-evse needs to talk to
// the EVerest broker on the same host or container. Its methods are safe
// for concurrent use.
type Client struct {
	conn net.Conn

	writeMu sync.Mutex

	mu       sync.Mutex
	subs     []subscription
	acks     map[uint16]chan []byte
	nextID   uint16
	closeErr error

	// heard tells that the broker sent a packet since the last PINGREQ, and
	// busy that the read loop handles one, which can wait for a reader.
	heard atomic.Bool
	busy  atomic.Bool

	done chan struct{}
	once sync.Once
}

// Dial opens a TCP connection to the broker at address (host:port), sends
// CONNECT with a clean session and waits for CONNACK. The context bounds
// the dial and the handshake.
func Dial(ctx context.Context, address, clientID string) (*Client, error) {
	var dialer net.Dialer

	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("mqtt: dial %s: %w", address, err)
	}

	client, err := Connect(ctx, conn, clientID)
	if err != nil {
		_ = conn.Close() // Connect leaves conn to its caller on an error

		return nil, err
	}

	return client, nil
}

// Connect runs the MQTT handshake on an open connection and returns the
// client that owns it. It clears a deadline that conn has. The client closes
// conn when it is closed. When Connect returns an error, conn stays open and
// the caller closes it. The client id has at most 65535 bytes (MQTT 3.1.1
// section 1.5.3).
func Connect(
	ctx context.Context,
	conn net.Conn,
	clientID string,
) (*Client, error) {
	if len(clientID) > maxStringLength {
		return nil, fmt.Errorf("%w: client id over %d bytes",
			ErrProtocol, maxStringLength)
	}

	// A deadline in the past ends a read or a write that waits.
	stop := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now()) // net.Pipe and TCP both accept it
	})

	reader := bufio.NewReader(conn)
	err := handshake(conn, reader, clientID)

	if !stop() {
		return nil, fmt.Errorf("mqtt: connect: %w", ctx.Err())
	}

	if err != nil {
		return nil, err
	}

	_ = conn.SetDeadline(time.Time{}) // one that the caller had set

	client := &Client{
		conn:     conn,
		writeMu:  sync.Mutex{},
		mu:       sync.Mutex{},
		subs:     nil,
		acks:     map[uint16]chan []byte{},
		nextID:   noPacketID,
		closeErr: nil,
		heard:    atomic.Bool{},
		busy:     atomic.Bool{},
		done:     make(chan struct{}),
		once:     sync.Once{},
	}

	client.heard.Store(true) // the broker sent CONNACK

	go client.readLoop(reader)
	go client.pingLoop()

	return client, nil
}

// handshake sends CONNECT and reads the answer of the broker.
func handshake(conn io.Writer, reader *bufio.Reader, clientID string) error {
	_, err := conn.Write(encodeConnect(clientID, KeepAlive))
	if err != nil {
		return fmt.Errorf("mqtt: send CONNECT: %w", err)
	}

	packet, err := readPacket(reader)
	if err != nil {
		return fmt.Errorf("mqtt: read CONNACK: %w", err)
	}

	return checkConnack(packet)
}

// Publish sends one message at QoS 0. The topic name has 1 to 65535 bytes
// and no wildcard (MQTT 3.1.1 sections 3.3.2.1 and 4.7.3).
func (c *Client) Publish(topic string, payload []byte) error {
	err := validTopic(topic)
	if err != nil {
		return err
	}

	err = c.write(encodePublish(topic, payload))
	if err != nil {
		return fmt.Errorf("mqtt: publish %s: %w", topic, err)
	}

	return nil
}

// Subscribe subscribes to one topic filter at QoS 0 and returns the
// channel that receives the matching messages. The filter may hold the
// wildcards + and # (MQTT 3.1.1 section 4.7). The channel is closed when
// the client closes. The caller must keep reading it: a full channel holds
// back every other subscription.
func (c *Client) Subscribe(
	ctx context.Context,
	filter string,
) (<-chan Message, error) {
	err := validFilter(filter)
	if err != nil {
		return nil, err
	}

	sub := subscription{
		filter: filter, out: make(chan Message, subscriptionBuffer),
		gone: make(chan struct{}),
	}

	packetID, ack, err := c.register(sub)
	if err != nil {
		return nil, err
	}

	err = c.write(encodeSubscribe(packetID, filter))
	if err == nil {
		err = c.awaitSuback(ctx, ack)
	}

	if err != nil {
		c.unregister(packetID, sub)

		return nil, fmt.Errorf("mqtt: subscribe %s: %w", filter, err)
	}

	return sub.out, nil
}

// Done is closed when the client is closed or loses its connection.
func (c *Client) Done() <-chan struct{} {
	return c.done
}

// Err returns why the client stopped. The error wraps [ErrClosed] after Close
// and when the connection was lost, or [ErrProtocol]. It is nil while the
// client runs.
func (c *Client) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.closeErr
}

// closeWait bounds how long Close waits to send DISCONNECT.
const closeWait = time.Second

// Close sends DISCONNECT, waiting at most one second, and closes the
// connection. It always returns nil, so that Client is an io.Closer: the
// connection closes whether DISCONNECT was sent or not. Close does not wait
// for the read loop; wait on [Client.Done] for that.
func (c *Client) Close() error {
	// It also ends a write that holds DISCONNECT up.
	limit := time.AfterFunc(closeWait, func() { c.shutdown(ErrClosed) })
	defer limit.Stop()

	_ = c.write(encodeDisconnect()) // best effort: the socket closes anyway
	c.shutdown(ErrClosed)

	return nil
}

// register adds the subscription and returns a new packet identifier with
// the channel that receives its SUBACK return codes.
func (c *Client) register(sub subscription) (uint16, chan []byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closeErr != nil {
		return noPacketID, nil, c.closeErr
	}

	c.nextID++
	if c.nextID == noPacketID { // packet identifiers are non-zero
		c.nextID++
	}

	ack := make(chan []byte, ackBuffer)
	c.acks[c.nextID] = ack
	c.subs = append(c.subs, sub)

	return c.nextID, ack, nil
}

// unregister removes a subscription that failed, and ends a delivery that
// waits on its channel, which nobody reads.
func (c *Client) unregister(packetID uint16, failed subscription) {
	close(failed.gone)

	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.acks, packetID)

	c.subs = slices.DeleteFunc(c.subs, func(sub subscription) bool {
		return sub.out == failed.out
	})
}

// awaitSuback waits for the SUBACK of one filter and checks its return
// code (MQTT 3.1.1 section 3.9.3).
func (c *Client) awaitSuback(ctx context.Context, ack chan []byte) error {
	select {
	case codes, open := <-ack:
		if !open {
			return ErrClosed
		}

		if len(codes) != filtersPerSubscribe ||
			codes[firstCode] > maxGrantedQoS {
			return ErrSubscribeFailed
		}

		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for SUBACK: %w", ctx.Err())
	case <-c.done:
		return ErrClosed
	}
}

// write sends a packet. The client ends when that fails, since the broker can
// have a part of the packet, and when the broker does not take it.
func (c *Client) write(packet []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	limit := time.AfterFunc(pingEvery, func() {
		c.shutdown(fmt.Errorf("%w: the broker does not read", ErrClosed))
	})
	defer limit.Stop()

	_, err := c.conn.Write(packet)
	if err != nil {
		err = fmt.Errorf("%w: %w", ErrClosed, err)
		c.shutdown(err)
	}

	return err
}

// shutdown records why the client stops, closes the connection and Done.
// The read loop then ends and closes the subscription channels.
func (c *Client) shutdown(cause error) {
	c.once.Do(func() {
		c.mu.Lock()
		c.closeErr = cause
		c.mu.Unlock()

		_ = c.conn.Close() // the cause above is what callers see
		close(c.done)
	})
}

// release closes every subscription and pending SUBACK channel. Only the
// read loop calls it, after its last delivery, so no send can follow.
func (c *Client) release() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, sub := range c.subs {
		close(sub.out)
	}

	for id, ack := range c.acks {
		close(ack)
		delete(c.acks, id)
	}

	c.subs = nil
}

func (c *Client) readLoop(reader *bufio.Reader) {
	defer c.release()

	for {
		err := c.readOne(reader)
		if err != nil {
			c.shutdown(err)

			return
		}
	}
}

// readOne reads and handles one packet. A connection that ends in any way is
// [ErrClosed].
func (c *Client) readOne(reader *bufio.Reader) error {
	packet, err := readPacket(reader)

	switch {
	case errors.Is(err, ErrProtocol):
		return err
	case err != nil:
		return fmt.Errorf("%w: %w", ErrClosed, err)
	}

	c.busy.Store(true)
	defer c.busy.Store(false)
	defer c.heard.Store(true) // before busy ends

	return c.handle(packet)
}

func (c *Client) handle(packet rawPacket) error {
	switch packet.kind {
	case packetPublish:
		msg, err := decodePublish(packet)
		if err != nil {
			return err
		}

		c.deliver(msg)

		return nil
	case packetSuback:
		packetID, codes, err := decodeSuback(packet.body)
		if err != nil {
			return err
		}

		c.mu.Lock()
		ack, ok := c.acks[packetID]
		delete(c.acks, packetID)
		c.mu.Unlock()

		if ok {
			ack <- codes
		}

		return nil
	case packetPingresp:
		return nil
	default:
		return fmt.Errorf("%w: unexpected packet type %d",
			ErrProtocol, packet.kind)
	}
}

func (c *Client) deliver(msg Message) {
	c.mu.Lock()

	targets := make([]subscription, noLength, len(c.subs))
	for _, sub := range c.subs {
		if Match(sub.filter, msg.Topic) {
			targets = append(targets, sub)
		}
	}

	c.mu.Unlock()

	for _, sub := range targets {
		select {
		case sub.out <- msg:
		case <-sub.gone:
		case <-c.done:
			return
		}
	}
}

// pingLoop sends PINGREQ, and ends the client when the broker is silent.
func (c *Client) pingLoop() {
	ticker := time.NewTicker(pingEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			err := c.ping()
			if err != nil {
				c.shutdown(err)

				return
			}

			// The broker has the whole interval, also after a slow write.
			ticker.Reset(pingEvery)
		case <-c.done:
			return
		}
	}
}

// ping sends PINGREQ. A silent broker is lost, but not while the read loop
// waits for a reader: its answer waits behind that packet.
func (c *Client) ping() error {
	if !c.busy.Load() && !c.heard.Swap(false) {
		return fmt.Errorf("%w: the broker does not answer", ErrClosed)
	}

	return c.write(encodePingreq())
}
