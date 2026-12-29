//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package mqtt

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

const (
	topicAB       = "a/b"
	allBelowA     = "a/#"
	finance       = "/finance"
	wantProtocol  = "got %v, want ErrProtocol"
	keepAliveTest = 30 * time.Second
	packetIDTest  = 7
	subackIDTest  = 9
	qos1Flags     = 0x02
	emptyFlags    = 0
	noCode        = "00"

	// The edges of the remaining length table, MQTT 3.1.1 section 2.2.3.
	zeroLength    = 0
	oneByteMax    = 127
	twoBytesMin   = 128
	twoBytesMax   = 16383
	threeBytesMin = 16384
)

// wire turns a hex dump with spaces into bytes. Test fixtures use it, so
// each packet reads as on the wire.
func wire(t *testing.T, dump string) []byte {
	t.Helper()

	out, err := hex.DecodeString(strings.ReplaceAll(dump, " ", ""))
	if err != nil {
		t.Fatalf("bad fixture %q: %v", dump, err)
	}

	return out
}

func read(t *testing.T, data []byte) rawPacket {
	t.Helper()

	got, err := readPacket(bufio.NewReader(bytes.NewReader(data)))
	if err != nil {
		t.Fatalf("readPacket: %v", err)
	}

	return got
}

// MQTT 3.1.1 section 3.1: CONNECT with protocol name "MQTT", level 4,
// clean session and the keep alive in seconds.
func TestEncodeConnect(t *testing.T) {
	t.Parallel()

	got := encodeConnect("vevse", keepAliveTest)
	want := wire(t, "10 11 0004 4d515454 04 02 001e 0005 7665767365")

	if !bytes.Equal(got, want) {
		t.Errorf("got % x, want % x", got, want)
	}
}

// MQTT 3.1.1 section 3.8.1: SUBSCRIBE has the reserved flags 0010.
func TestEncodeSubscribe(t *testing.T) {
	t.Parallel()

	got := encodeSubscribe(packetIDTest, allBelowA)
	want := wire(t, "82 08 0007 0003 612f23 00")

	if !bytes.Equal(got, want) {
		t.Errorf("got % x, want % x", got, want)
	}
}

// MQTT 3.1.1 section 2.2.3: the remaining length is a variable length
// integer, 7 bits per byte. The cases are the edges of the spec's table.
func TestRemainingLength(t *testing.T) {
	t.Parallel()

	tests := []struct {
		length int
		want   string
	}{
		{zeroLength, "00"},
		{oneByteMax, "7f"},
		{twoBytesMin, "8001"},
		{twoBytesMax, "ff7f"},
		{threeBytesMin, "808001"},
	}

	for _, test := range tests {
		got := appendRemaining(nil, test.length)
		if !bytes.Equal(got, wire(t, test.want)) {
			t.Errorf("%d: got % x, want %s", test.length, got, test.want)
		}

		payload := bytes.Repeat([]byte{'x'}, test.length)
		back := read(t, encodePublish("t", payload))

		msg, err := decodePublish(back)
		if err != nil || !bytes.Equal(msg.Payload, payload) {
			t.Errorf("%d: round trip failed: %v", test.length, err)
		}
	}
}

// MQTT 3.1.1 section 2.2.3: at most four bytes of remaining length.
func TestReadPacketRefusesLongLength(t *testing.T) {
	t.Parallel()

	data := wire(t, "30 ffffffff01")

	_, err := readPacket(bufio.NewReader(bytes.NewReader(data)))
	if !errors.Is(err, ErrProtocol) {
		t.Errorf(wantProtocol, err)
	}
}

// The length needs no more memory than the packet: this one has no body.
func TestReadPacketRefusesLargePacket(t *testing.T) {
	t.Parallel()

	data := wire(t, "30 818040") // 1 MiB and 1 byte

	_, err := readPacket(bufio.NewReader(bytes.NewReader(data)))
	if !errors.Is(err, ErrProtocol) {
		t.Errorf(wantProtocol, err)
	}
}

// A connection that ends inside a packet is no error of the protocol.
func TestReadPacketCutShort(t *testing.T) {
	t.Parallel()

	for _, dump := range []string{"30", "30 80", "30 05", "30 05 00"} {
		_, err := readPacket(bufio.NewReader(bytes.NewReader(wire(t, dump))))
		if !errors.Is(err, io.ErrUnexpectedEOF) ||
			errors.Is(err, ErrProtocol) {
			t.Errorf("%s: got %v, want ErrUnexpectedEOF", dump, err)
		}
	}
}

func TestDecodePublish(t *testing.T) {
	t.Parallel()

	msg, err := decodePublish(read(t, encodePublish(topicAB, []byte("hi"))))
	if err != nil {
		t.Fatal(err)
	}

	if msg.Topic != topicAB || string(msg.Payload) != "hi" {
		t.Errorf("got %q %q", msg.Topic, msg.Payload)
	}
}

// MQTT 3.1.1 section 3.8.4: the broker sends at most the QoS of the
// subscription, which is 0.
func TestDecodePublishRefusesQoS1(t *testing.T) {
	t.Parallel()

	packet := rawPacket{kind: packetPublish, flags: qos1Flags, body: nil}

	_, err := decodePublish(packet)
	if !errors.Is(err, ErrProtocol) {
		t.Errorf(wantProtocol, err)
	}
}

// MQTT 3.1.1 section 1.5.3: a string is a length prefix and UTF-8 bytes.
func TestDecodeRefusesBadString(t *testing.T) {
	t.Parallel()

	for _, dump := range []string{noCode, "0005 61", "0001 ff"} {
		packet := rawPacket{
			kind:  packetPublish,
			flags: emptyFlags,
			body:  wire(t, dump),
		}

		_, err := decodePublish(packet)
		if !errors.Is(err, ErrProtocol) {
			t.Errorf("%s: got %v, want ErrProtocol", dump, err)
		}
	}
}

// MQTT 3.1.1 section 3.2.2.3: a non-zero CONNACK return code refuses the
// connection.
func TestCheckConnack(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		kind byte
		body string
		want error
	}{
		{"accepted", packetConnack, "0000", nil},
		{"not authorized", packetConnack, "0005", ErrRefused},
		{"wrong type", packetSuback, "0000", ErrProtocol},
		{"short", packetConnack, "00", ErrProtocol},
	}

	for _, test := range tests {
		packet := rawPacket{
			kind:  test.kind,
			flags: emptyFlags,
			body:  wire(t, test.body),
		}

		err := checkConnack(packet)
		if !errors.Is(err, test.want) {
			t.Errorf("%s: got %v, want %v", test.name, err, test.want)
		}
	}
}

// MQTT 3.1.1 section 3.9: SUBACK is the packet identifier and one return
// code per filter.
func TestDecodeSuback(t *testing.T) {
	t.Parallel()

	packetID, codes, err := decodeSuback(wire(t, "0009"+noCode))
	if err != nil || packetID != subackIDTest ||
		!bytes.Equal(codes, wire(t, noCode)) {
		t.Errorf("got %d % x %v", packetID, codes, err)
	}

	_, _, err = decodeSuback(wire(t, "0009"))
	if !errors.Is(err, ErrProtocol) {
		t.Errorf(wantProtocol, err)
	}
}

// MQTT 3.1.1 section 4.7.1: # only as the whole last level, + only as a
// whole level.
func TestValidFilter(t *testing.T) {
	t.Parallel()

	good := []string{"a", topicAB, "#", allBelowA, "+", "a/+/c", "+/+"}
	bad := []string{"", "a#", "a/#/b", "a+", "a/b+/c", "#/a"}

	for _, filter := range good {
		err := validFilter(filter)
		if err != nil {
			t.Errorf("%q: %v", filter, err)
		}
	}

	for _, filter := range bad {
		err := validFilter(filter)
		if !errors.Is(err, ErrProtocol) {
			t.Errorf("%q: got %v, want ErrProtocol", filter, err)
		}
	}
}

// MQTT 3.1.1 sections 4.7.1.2 and 4.7.1.3, with the examples of the spec.
func TestMatch(t *testing.T) {
	t.Parallel()

	const brokerTopic = "$SYS/uptime"

	tests := []struct {
		filter, topic string
		want          bool
	}{
		{"sport/tennis/player1/#", "sport/tennis/player1", true},
		{"sport/tennis/player1/#", "sport/tennis/player1/ranking", true},
		{"sport/#", "sport", true},
		{"sport/tennis/+", "sport/tennis/player1", true},
		{"sport/tennis/+", "sport/tennis/player1/tournament", false},
		{"sport/+", "sport", false},
		{"sport/+", "sport/", true},
		{"+/+", finance, true},
		{"/+", finance, true},
		{"+", finance, false},
		{topicAB, topicAB, true},
		{topicAB, "a/c", false},
		{multiLevel, brokerTopic, false},
		{"+/uptime", brokerTopic, false},
		{"$SYS/#", brokerTopic, true},
	}

	for _, test := range tests {
		got := Match(test.filter, test.topic)
		if got != test.want {
			t.Errorf("Match(%q, %q) = %v, want %v",
				test.filter, test.topic, got, test.want)
		}
	}
}

func FuzzReadPacket(f *testing.F) {
	f.Add(encodePublish(topicAB, []byte("x")))
	f.Add([]byte("\x90\x03\x00\x01\x00"))
	f.Add([]byte("\x20\x02\x00\x00"))

	f.Fuzz(func(_ *testing.T, data []byte) {
		packet, err := readPacket(bufio.NewReader(bytes.NewReader(data)))
		if err != nil {
			return
		}

		switch packet.kind {
		case packetPublish:
			_, _ = decodePublish(packet)
		case packetSuback:
			_, _, _ = decodeSuback(packet.body)
		case packetConnack:
			_ = checkConnack(packet)
		default:
		}
	})
}

// MQTT 3.1.1 sections 3.3.2.1 and 4.7.3: a topic name has at least one
// byte, at most 65535, and no wildcard.
func TestValidTopic(t *testing.T) {
	t.Parallel()

	tooLong := strings.Repeat("a", maxStringLength+lastOffset)
	bad := []string{"", allBelowA, "a/+/b", singleLevel, tooLong}

	err := validTopic(topicAB)
	if err != nil {
		t.Errorf("%q: %v", topicAB, err)
	}

	for _, topic := range bad {
		err := validTopic(topic)
		if !errors.Is(err, ErrProtocol) {
			t.Errorf("%.20q: got %v, want ErrProtocol", topic, err)
		}
	}
}
