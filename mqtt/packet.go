// SPDX-License-Identifier: MIT

package mqtt

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

// Control packet types of MQTT 3.1.1 (section 2.2.1).
const (
	packetConnect    byte = 1
	packetConnack    byte = 2
	packetPublish    byte = 3
	packetSubscribe  byte = 8
	packetSuback     byte = 9
	packetPingreq    byte = 12
	packetPingresp   byte = 13
	packetDisconnect byte = 14
)

// Wire constants of MQTT 3.1.1.
const (
	protocolLevel     = 4         // section 3.1.2.2
	flagCleanSession  = 0x02      // section 3.1.2.4
	subscribeFlags    = 0x02      // section 3.8.1: reserved bits 0010
	publishQoSMask    = 0x06      // section 3.3.1.2
	maxRemainingBytes = 4         // section 2.2.3
	maxRemaining      = 268435455 // section 2.2.3
	maxPacket         = 1 << 20   // our own limit, for the memory it takes
	maxStringLength   = 65535     // section 1.5.3
	lengthPrefixBytes = 2
	connackLength     = 2
	connackCodeAt     = 1 // section 3.2.2.3: the second byte
	connackAccepted   = 0
	typeShift         = 4
	lowNibble         = 0x0f
	varintMask        = 0x7f
	varintMore        = 0x80
	varintShift       = 7
	noFlags           = 0
	qos0              = 0
	noPacketID        = 0
	noLength          = 0
	lastOffset        = 1
)

// errMalformed is wrapped in ErrProtocol for a packet that does not parse.
var errMalformed = errors.New("malformed packet")

// rawPacket is one control packet: its type, the flags of its first byte
// and the bytes after the remaining length.
type rawPacket struct {
	kind  byte
	flags byte
	body  []byte
}

// appendString appends a length-prefixed UTF-8 string (MQTT 3.1.1
// section 1.5.3). Callers keep text at most maxStringLength bytes.
func appendString(buf []byte, text string) []byte {
	size := uint16(len(text)) //nolint:gosec // callers check the length

	buf = binary.BigEndian.AppendUint16(buf, size)

	return append(buf, text...)
}

func appendRemaining(buf []byte, length int) []byte {
	for {
		digit := byte(length & varintMask)
		length >>= varintShift

		if length != noLength {
			digit |= varintMore
		}

		buf = append(buf, digit)

		if length == noLength {
			return buf
		}
	}
}

func packet(kind, flags byte, body []byte) []byte {
	out := []byte{kind<<typeShift | flags}
	out = appendRemaining(out, len(body))

	return append(out, body...)
}

func encodeConnect(clientID string, keepAlive time.Duration) []byte {
	var body []byte

	body = appendString(body, "MQTT")
	body = append(body, protocolLevel, flagCleanSession)
	seconds := uint16(keepAlive / time.Second) //nolint:gosec // KeepAlive is 30

	body = binary.BigEndian.AppendUint16(body, seconds)
	body = appendString(body, clientID)

	return packet(packetConnect, noFlags, body)
}

func encodePublish(topic string, payload []byte) []byte {
	body := appendString(nil, topic)

	return packet(packetPublish, noFlags, append(body, payload...))
}

func encodeSubscribe(packetID uint16, filter string) []byte {
	body := binary.BigEndian.AppendUint16(nil, packetID)
	body = appendString(body, filter)
	body = append(body, qos0) // the requested QoS

	return packet(packetSubscribe, subscribeFlags, body)
}

func encodePingreq() []byte {
	return packet(packetPingreq, noFlags, nil)
}

func encodeDisconnect() []byte {
	return packet(packetDisconnect, noFlags, nil)
}

// readPacket reads one control packet. A connection that ends gives the error
// of the reader, without [ErrProtocol].
func readPacket(reader *bufio.Reader) (rawPacket, error) {
	first, err := reader.ReadByte()
	if err != nil {
		return rawPacket{}, err //nolint:wrapcheck // io.EOF must stay visible
	}

	length, err := readRemaining(reader)
	if err != nil {
		return rawPacket{}, err
	}

	if length > maxPacket {
		return rawPacket{}, fmt.Errorf("%w: a packet of %d bytes, over %d",
			ErrProtocol, length, maxPacket)
	}

	body := make([]byte, length)

	_, err = io.ReadFull(reader, body)
	if err != nil {
		return rawPacket{}, cutShort(err)
	}

	return rawPacket{
		kind:  first >> typeShift,
		flags: first & lowNibble,
		body:  body,
	}, nil
}

// readRemaining reads the remaining length (MQTT 3.1.1 section 2.2.3).
func readRemaining(reader *bufio.Reader) (int, error) {
	length := noLength

	for position := range maxRemainingBytes {
		digit, err := reader.ReadByte()
		if err != nil {
			return noLength, cutShort(err)
		}

		length |= int(digit&varintMask) << (varintShift * position)

		if digit&varintMore == noFlags {
			return length, nil
		}
	}

	return noLength, fmt.Errorf("%w: remaining length over %d",
		ErrProtocol, maxRemaining)
}

// cutShort wraps the error of a read inside a packet.
func cutShort(cause error) error {
	if errors.Is(cause, io.EOF) {
		cause = io.ErrUnexpectedEOF
	}

	return fmt.Errorf("mqtt: inside a packet: %w", cause)
}

// protocolError wraps cause in ErrProtocol.
func protocolError(cause error) error {
	return fmt.Errorf("%w: %w", ErrProtocol, cause)
}

func readString(body []byte) (string, []byte, error) {
	if len(body) < lengthPrefixBytes {
		return "", nil, protocolError(errMalformed)
	}

	size := int(binary.BigEndian.Uint16(body))
	body = body[lengthPrefixBytes:]

	if len(body) < size {
		return "", nil, protocolError(errMalformed)
	}

	text := string(body[:size])
	if !utf8.ValidString(text) {
		return "", nil, fmt.Errorf("%w: string is not UTF-8", ErrProtocol)
	}

	return text, body[size:], nil
}

func checkConnack(packet rawPacket) error {
	if packet.kind != packetConnack || len(packet.body) != connackLength {
		return fmt.Errorf("%w: expected CONNACK", ErrProtocol)
	}

	code := packet.body[connackCodeAt]
	if code != connackAccepted {
		return fmt.Errorf("%w: return code %d", ErrRefused, code)
	}

	return nil
}

// decodePublish reads a PUBLISH packet. The client subscribes at QoS 0,
// and a broker delivers at most the QoS of the subscription (MQTT 3.1.1
// section 3.8.4), so a higher QoS is a protocol error.
func decodePublish(packet rawPacket) (Message, error) {
	if packet.flags&publishQoSMask != noFlags {
		return Message{}, fmt.Errorf("%w: PUBLISH above QoS 0", ErrProtocol)
	}

	topic, rest, err := readString(packet.body)
	if err != nil {
		return Message{}, err
	}

	return Message{Topic: topic, Payload: rest}, nil
}

func decodeSuback(body []byte) (uint16, []byte, error) {
	if len(body) <= lengthPrefixBytes {
		return noPacketID, nil, protocolError(errMalformed)
	}

	return binary.BigEndian.Uint16(body), body[lengthPrefixBytes:], nil
}

// validTopic checks a topic name: 1 to 65535 bytes and no wildcard (MQTT
// 3.1.1 sections 3.3.2.1 and 4.7.3).
func validTopic(topic string) error {
	if topic == "" || len(topic) > maxStringLength {
		return fmt.Errorf("%w: topic name must have 1 to %d bytes",
			ErrProtocol, maxStringLength)
	}

	if strings.ContainsAny(topic, multiLevel+singleLevel) {
		return fmt.Errorf("%w: topic name %q has a wildcard",
			ErrProtocol, topic)
	}

	return nil
}

// The topic filter wildcards of MQTT 3.1.1 section 4.7.1.
const (
	multiLevel  = "#"
	singleLevel = "+"
)

// validFilter checks a topic filter against MQTT 3.1.1 section 4.7: not
// empty, at most 65535 bytes, # only as the last level and + only as a
// whole level.
func validFilter(filter string) error {
	if filter == "" || len(filter) > maxStringLength {
		return fmt.Errorf("%w: topic filter must have 1 to %d bytes",
			ErrProtocol, maxStringLength)
	}

	levels := strings.Split(filter, separator)
	last := len(levels) - lastOffset

	for position, level := range levels {
		if !validLevel(level, position == last) {
			return fmt.Errorf("%w: wildcard misplaced in %q",
				ErrProtocol, filter)
		}
	}

	return nil
}

// validLevel reports whether one level of a topic filter uses its
// wildcards correctly.
func validLevel(level string, last bool) bool {
	switch {
	case strings.Contains(level, multiLevel):
		return level == multiLevel && last
	case strings.Contains(level, singleLevel):
		return level == singleLevel
	default:
		return true
	}
}

// Match reports whether topic matches the topic filter, with the
// wildcards + (one level) and # (this level and every level below) of
// MQTT 3.1.1 section 4.7. A filter that starts with a wildcard matches no
// topic that starts with $, such as $SYS/broker/uptime (section 4.7.2).
func Match(filter, topic string) bool {
	if strings.HasPrefix(topic, "$") && !strings.HasPrefix(filter, "$") {
		return false
	}

	filterLevels := strings.Split(filter, separator)
	topicLevels := strings.Split(topic, separator)

	for position, level := range filterLevels {
		switch {
		case level == multiLevel:
			return true
		case position >= len(topicLevels):
			return false
		case level != singleLevel && level != topicLevels[position]:
			return false
		}
	}

	return len(filterLevels) == len(topicLevels)
}
