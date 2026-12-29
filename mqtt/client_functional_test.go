//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package mqtt

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// broker is the far end of a net.Pipe that plays an MQTT broker, one packet
// at a time, as the test tells it.
type broker struct {
	t      *testing.T
	conn   net.Conn
	reader *bufio.Reader
}

func (b broker) expect(kind byte) rawPacket {
	b.t.Helper()

	packet, err := readPacket(b.reader)
	if err != nil {
		b.t.Errorf("broker read: %v", err)

		return rawPacket{kind: noFlags, flags: noFlags, body: nil}
	}

	if packet.kind != kind {
		b.t.Errorf("broker got packet type %d, want %d", packet.kind, kind)
	}

	return packet
}

func (b broker) send(wire []byte) {
	b.t.Helper()

	_, err := b.conn.Write(wire)
	if err != nil {
		b.t.Errorf("broker write: %v", err)
	}
}

// floodSize is more than a subscription and the read loop hold.
const floodSize = subscriptionBuffer + 2

// flood sends more messages than a client without a reader takes.
func (b broker) flood() {
	b.t.Helper()

	for range floodSize {
		b.send(encodePublish(topicA, nil))
	}
}

const (
	testWait     = 5 * time.Second
	clientName   = "test"
	topicA       = "a"
	topicOther   = "other"
	wantClosed   = "Err() = %v, want ErrClosed"
	sessionTopic = "everest_api/1/evse_manager_consumer/evse_1/e2m/" +
		"session_event"
	sessionsFilter  = "everest_api/1/evse_manager_consumer/+/e2m/#"
	enableTopic     = "everest_external/nodered/1/carsim/cmd/enable"
	idBytes         = 2
	loopback        = "127.0.0.1:0"
	subackRefused   = 0x80 // MQTT 3.1.1 section 3.9.3
	wantProtocolErr = "got %v, want ErrProtocol"
)

// CONNACK bodies: session present 0, return code 0 (accepted) or 5 (not
// authorized), MQTT 3.1.1 section 3.2.2.3.
const (
	connackOK     = "\x00\x00"
	connackDenied = "\x00\x05"
)

func testContext(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), testWait)
	t.Cleanup(cancel)

	return ctx
}

// connected returns a client connected to a fake broker.
func connected(t *testing.T) (*Client, broker) {
	t.Helper()

	clientEnd, brokerEnd := net.Pipe()
	far := broker{t: t, conn: brokerEnd, reader: bufio.NewReader(brokerEnd)}

	go func() {
		far.expect(packetConnect)
		far.send(packet(packetConnack, noFlags, []byte(connackOK)))
	}()

	client, err := Connect(testContext(t), clientEnd, clientName)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}

	t.Cleanup(func() { _ = client.Close() })

	return client, far
}

func subscribe(
	t *testing.T,
	client *Client,
	far broker,
	filter string,
) <-chan Message {
	t.Helper()

	done := make(chan struct{})

	go func() {
		defer close(done)

		sub := far.expect(packetSubscribe)
		packetID := sub.body[:idBytes]
		far.send(packet(packetSuback, noFlags, append(packetID, noFlags)))
	}()

	messages, err := client.Subscribe(testContext(t), filter)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	<-done

	return messages
}

func TestClientPublish(t *testing.T) {
	t.Parallel()

	client, far := connected(t)
	got := make(chan Message, ackBuffer)

	go func() {
		msg, err := decodePublish(far.expect(packetPublish))
		if err != nil {
			t.Error(err)
		}

		got <- msg
	}()

	err := client.Publish(enableTopic, []byte("true"))
	if err != nil {
		t.Fatal(err)
	}

	msg := <-got
	if msg.Topic != enableTopic || string(msg.Payload) != "true" {
		t.Errorf("broker got %q %q", msg.Topic, msg.Payload)
	}
}

// Each subscription receives the messages its filter matches, and only
// those.
func TestClientSubscribeRoutesByFilter(t *testing.T) {
	t.Parallel()

	client, far := connected(t)
	sessions := subscribe(t, client, far, sessionsFilter)
	all := subscribe(t, client, far, "#")

	far.send(encodePublish(sessionTopic, []byte(`{}`)))
	far.send(encodePublish("other/topic", []byte("x")))

	first := <-sessions
	if first.Topic != sessionTopic {
		t.Errorf("sessions got %q", first.Topic)
	}

	for _, want := range []string{first.Topic, "other/topic"} {
		msg := <-all
		if msg.Topic != want {
			t.Errorf("all got %q, want %q", msg.Topic, want)
		}
	}

	select {
	case msg := <-sessions:
		t.Errorf("sessions got %q, want nothing", msg.Topic)
	default:
	}
}

// MQTT 3.1.1 section 3.9.3: return code 0x80 refuses the subscription.
func TestClientSubscribeRefused(t *testing.T) {
	t.Parallel()

	client, far := connected(t)

	go func() {
		sub := far.expect(packetSubscribe)
		far.send(packet(packetSuback, noFlags,
			append(sub.body[:idBytes], subackRefused)))
	}()

	_, err := client.Subscribe(testContext(t), topicA)
	if !errors.Is(err, ErrSubscribeFailed) {
		t.Errorf("got %v, want ErrSubscribeFailed", err)
	}
}

func TestClientSubscribeRefusesBadFilter(t *testing.T) {
	t.Parallel()

	client, _ := connected(t)

	_, err := client.Subscribe(testContext(t), "a/#/b")
	if !errors.Is(err, ErrProtocol) {
		t.Errorf("got %v, want ErrProtocol", err)
	}
}

// A lost connection closes Done and every subscription channel.
func TestClientConnectionLost(t *testing.T) {
	t.Parallel()

	client, far := connected(t)
	messages := subscribe(t, client, far, "#")

	_ = far.conn.Close()

	<-client.Done()

	if _, open := <-messages; open {
		t.Error("subscription channel still open")
	}

	if !errors.Is(client.Err(), ErrClosed) {
		t.Errorf(wantClosed, client.Err())
	}

	err := client.Publish(topicA, nil)
	if !errors.Is(err, ErrClosed) {
		t.Errorf("Publish after loss: got %v, want ErrClosed", err)
	}

	_, err = client.Subscribe(testContext(t), topicA)
	if !errors.Is(err, ErrClosed) {
		t.Errorf("Subscribe after loss: got %v, want ErrClosed", err)
	}
}

// A connection that ends in any other way than with a FIN is lost too.
func TestClientConnectionReset(t *testing.T) {
	t.Parallel()

	const now = 0 // seconds that the close waits: it sends a RST

	client, conn := dialed(t)

	err := errors.Join(conn.SetLinger(now), conn.Close())
	if err != nil {
		t.Fatal(err)
	}

	<-client.Done()

	if !errors.Is(client.Err(), ErrClosed) {
		t.Errorf(wantClosed, client.Err())
	}
}

func TestClientConnectionCutInAPacket(t *testing.T) {
	t.Parallel()

	client, far := connected(t)

	far.send([]byte("\x30\x05\x00"))

	_ = far.conn.Close()

	<-client.Done()

	if !errors.Is(client.Err(), ErrClosed) {
		t.Errorf(wantClosed, client.Err())
	}
}

// A subscription that fails holds nobody up, also when more messages came for
// it than its channel holds.
func TestClientSubscribeFailsWithMessages(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client, far := connected(t)
		other := subscribe(t, client, far, topicOther)

		go func() {
			far.expect(packetSubscribe)
			far.flood()
			far.send(encodePublish(topicOther, nil))
		}()

		_, err := client.Subscribe(testContext(t), topicA)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v, want DeadlineExceeded", err)
		}

		if msg := <-other; msg.Topic != topicOther {
			t.Errorf("got %q, want the message for the other", msg.Topic)
		}

		endBoth(client, far)
	})
}

// endBoth closes both ends of a client. Close needs a broker that reads.
func endBoth(client *Client, far broker) {
	_ = far.conn.Close()

	<-client.Done()
}

// A broker that hangs takes the pings and answers none.
func TestClientSilentBroker(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client, far := connected(t)
		begin := time.Now()

		go answerSubscribes(far) // it answers no ping

		<-client.Done()

		if took := time.Since(begin); took != KeepAlive {
			t.Errorf("the client noticed it after %s, want %s", took,
				KeepAlive)
		}

		if !errors.Is(client.Err(), ErrClosed) {
			t.Errorf(wantClosed, client.Err())
		}
	})
}

// A broker that does not read holds up a ping, or a message before it.
func TestClientBrokerDoesNotRead(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client, _ := connected(t)
		begin := time.Now()

		<-client.Done() // nobody takes the first ping

		if took := time.Since(begin); took != KeepAlive {
			t.Errorf("a ping: noticed after %s, want %s", took, KeepAlive)
		}

		client, _ = connected(t)
		begin = time.Now()

		err := client.Publish(topicA, nil)
		if !errors.Is(err, ErrClosed) {
			t.Errorf("Publish: got %v, want ErrClosed", err)
		}

		<-client.Done()

		if took := time.Since(begin); took != pingEvery {
			t.Errorf("a message: noticed after %s, want %s", took, pingEvery)
		}
	})
}

// The time that a slow broker needs to take a ping does not count as silence.
func TestClientSlowPing(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const slow = pingEvery - time.Second

		client, far := connected(t)

		time.Sleep(pingEvery + slow)
		far.expect(packetPingreq)
		time.Sleep(pingEvery - time.Second)
		far.send(packet(packetPingresp, noFlags, nil))
		far.expect(packetPingreq)

		if client.Err() != nil {
			t.Errorf("Err() = %v, want a client that runs", client.Err())
		}

		endBoth(client, far)
	})
}

// A reader that is slow holds the answers to the pings back. That is no
// reason to give the broker up.
func TestClientSlowReader(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const intervals = 2

		client, far := connected(t)
		messages := subscribe(t, client, far, topicA)

		go far.flood()
		go answerSubscribes(far) // it reads the pings

		time.Sleep(KeepAlive * intervals)

		if client.Err() != nil {
			t.Errorf("Err() = %v, want a client that waits", client.Err())
		}

		for range floodSize {
			<-messages
		}

		endBoth(client, far)
	})
}

// An unexpected packet type is a protocol error and ends the client.
func TestClientUnexpectedPacket(t *testing.T) {
	t.Parallel()

	client, far := connected(t)

	far.send(packet(packetConnect, noFlags, nil))
	<-client.Done()

	if !errors.Is(client.Err(), ErrProtocol) {
		t.Errorf("Err() = %v, want ErrProtocol", client.Err())
	}
}

func TestClientClose(t *testing.T) {
	t.Parallel()

	client, far := connected(t)

	go far.expect(packetDisconnect)

	err := client.Close()
	if err != nil {
		t.Fatal(err)
	}

	<-client.Done()
}

func TestConnectRefused(t *testing.T) {
	t.Parallel()

	clientEnd, brokerEnd := net.Pipe()
	far := broker{t: t, conn: brokerEnd, reader: bufio.NewReader(brokerEnd)}

	go func() {
		far.expect(packetConnect)
		far.send(packet(packetConnack, noFlags, []byte(connackDenied)))
	}()

	_, err := Connect(testContext(t), clientEnd, clientName)
	if !errors.Is(err, ErrRefused) {
		t.Errorf("got %v, want ErrRefused", err)
	}
}

func TestDialFails(t *testing.T) {
	t.Parallel()

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "tcp", loopback)
	if err != nil {
		t.Fatal(err)
	}

	address := listener.Addr().String()
	_ = listener.Close()

	_, err = Dial(testContext(t), address, clientName)
	if err == nil {
		t.Error("Dial to a closed port succeeded")
	}
}

func TestDialHandshake(t *testing.T) {
	t.Parallel()

	client, _ := dialed(t)

	_ = client.Close()
}

// dialed returns a client with a TCP connection, and the end of the broker.
func dialed(t *testing.T) (*Client, *net.TCPConn) {
	t.Helper()

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "tcp", loopback)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	conns := make(chan net.Conn, ackBuffer)

	go func() {
		defer close(conns)

		conn, err := listener.Accept()
		if err != nil {
			return
		}

		far := broker{t: t, conn: conn, reader: bufio.NewReader(conn)}
		far.expect(packetConnect)
		far.send(packet(packetConnack, noFlags, []byte(connackOK)))

		conns <- conn
	}()

	client, err := Dial(testContext(t), listener.Addr().String(), clientName)
	if err != nil {
		t.Fatal(err)
	}

	conn, isTCP := (<-conns).(*net.TCPConn)
	if !isTCP {
		t.Fatal("no TCP connection")
	}

	return client, conn
}

// answerSubscribes plays a broker that grants every SUBSCRIBE until the
// connection closes.
func answerSubscribes(far broker) {
	for {
		got, err := readPacket(far.reader)
		if err != nil {
			return
		}

		if got.kind == packetSubscribe {
			far.send(packet(packetSuback, noFlags,
				append(got.body[:idBytes], noFlags)))
		}
	}
}

// Publish and Subscribe are safe for concurrent use: run them at once
// under -race while the broker answers each packet.
func TestClientConcurrentUse(t *testing.T) {
	t.Parallel()

	const callers = 8

	client, far := connected(t)

	go answerSubscribes(far)

	errs := make(chan error, callers+callers)

	var group sync.WaitGroup

	for range callers {
		group.Go(func() { errs <- client.Publish(topicA, nil) })
		group.Go(func() {
			_, err := client.Subscribe(testContext(t), topicA)
			errs <- err
		})
	}

	group.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
}

// Publish refuses a topic name that MQTT 3.1.1 section 3.3.2.1 forbids,
// before it writes anything.
func TestClientPublishRefusesBadTopic(t *testing.T) {
	t.Parallel()

	client, _ := connected(t)

	err := client.Publish("a/#", nil)
	if !errors.Is(err, ErrProtocol) {
		t.Errorf(wantProtocolErr, err)
	}
}

// MQTT 3.1.1 section 1.5.3: the client id is a string of at most 65535
// bytes.
func TestConnectRefusesLongClientID(t *testing.T) {
	t.Parallel()

	clientEnd, brokerEnd := net.Pipe()

	t.Cleanup(func() {
		_ = clientEnd.Close()
		_ = brokerEnd.Close()
	})

	long := strings.Repeat("a", maxStringLength+lastOffset)

	_, err := Connect(testContext(t), clientEnd, long)
	if !errors.Is(err, ErrProtocol) {
		t.Errorf(wantProtocolErr, err)
	}
}

// A context that is cancelled ends the wait for a broker that never answers.
func TestConnect_cancelled(t *testing.T) {
	t.Parallel()

	clientEnd, brokerEnd := net.Pipe()

	t.Cleanup(func() {
		_ = clientEnd.Close()
		_ = brokerEnd.Close()
	})

	ctx, cancel := context.WithCancel(t.Context())
	far := broker{t: t, conn: brokerEnd, reader: bufio.NewReader(brokerEnd)}

	go func() {
		far.expect(packetConnect)
		cancel()
	}()

	_, err := Connect(ctx, clientEnd, clientName)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
}

// A deadline of the caller ends with the handshake.
func TestConnect_clearsTheDeadline(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		clientEnd, brokerEnd := net.Pipe()
		far := broker{t: t, conn: brokerEnd, reader: bufio.NewReader(brokerEnd)}

		err := clientEnd.SetDeadline(time.Now().Add(time.Second))
		if err != nil {
			t.Fatal(err)
		}

		go func() {
			far.expect(packetConnect)
			far.send(packet(packetConnack, noFlags, []byte(connackOK)))
		}()

		client, err := Connect(t.Context(), clientEnd, clientName)
		if err != nil {
			t.Fatal(err)
		}

		time.Sleep(testWait) // before the first PINGREQ
		synctest.Wait()

		if client.Err() != nil {
			t.Errorf("got %v, want a client that runs", client.Err())
		}

		_ = brokerEnd.Close()
		_ = client.Close()
	})
}

// MQTT 3.1.1 section 3.1.2.10: a client that has nothing to send sends
// PINGREQ within the keep alive interval.
func TestClientKeepsAlive(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client, far := connected(t)
		begin := time.Now()

		for range pingsPerKeepAlive {
			far.expect(packetPingreq)
			far.send(packet(packetPingresp, noFlags, nil))
		}

		if took := time.Since(begin); took != KeepAlive {
			t.Errorf("%d pings took %s, want %s", pingsPerKeepAlive, took,
				KeepAlive)
		}

		if client.Err() != nil {
			t.Errorf("Err() = %v, want nil", client.Err())
		}
	})
}
