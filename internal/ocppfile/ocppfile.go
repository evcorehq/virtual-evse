// SPDX-License-Identifier: MIT

// Package ocppfile reads the text of the OCPP messages that EVerest logs
// for a station (OCPPmulti MessageLogPath, format "log"; see
// render.OCPPLogDir). It knows the layout of the log and nothing about
// OCPP: the package ocpplog reads the messages.
package ocppfile

import (
	"bytes"
	"strings"
)

// The direction markers of a header line.
const (
	sentMarker     = ": ChargePoint>CentralSystem "
	receivedMarker = ": CentralSystem>ChargePoint "
)

// Message is one OCPP-J message in the log.
type Message struct {
	// Time is the time stamp EVerest wrote, as written.
	Time string
	// Sent is true for a message the station sent, false for one it
	// received.
	Sent bool
	// Text is the JSON text of the message, as written.
	Text []byte
}

func noMessage() Message {
	return Message{Time: "", Sent: false, Text: nil}
}

// Splitter finds the messages in a log, line by line. Make one with
// [NewSplitter].
type Splitter struct {
	head Message
	open bool
	body bytes.Buffer
}

// NewSplitter returns a splitter at the start of a log.
func NewSplitter() *Splitter {
	return &Splitter{head: noMessage(), open: false, body: bytes.Buffer{}}
}

// Line takes the next line, without its line end. It returns true when the
// line ends a message. Lines outside a message, such as "SYS> Connected", are
// skipped.
func (s *Splitter) Line(line string) (Message, bool) {
	head, isHead := headerOf(line)

	switch {
	case isHead:
		msg, complete := s.End()
		s.head, s.open = head, true

		return msg, complete
	case !s.open:
		return noMessage(), false
	case strings.TrimSpace(line) == "":
		return s.End()
	default:
		_, _ = s.body.WriteString(line + "\n") // a Buffer never fails

		return noMessage(), false
	}
}

// End returns the message being read, if any. Call it at the end of a log
// that is complete.
func (s *Splitter) End() (Message, bool) {
	text := bytes.TrimSpace(s.body.Bytes())
	if !s.open || string(text) == "" {
		return noMessage(), false
	}

	msg := s.head
	msg.Text = bytes.Clone(text)
	s.open = false
	s.body.Reset()

	return msg, true
}

func headerOf(line string) (Message, bool) {
	for _, marker := range []string{sentMarker, receivedMarker} {
		stamp, _, found := strings.Cut(line, marker)
		// A message can hold the text of a marker, but only after a quote.
		if found && !strings.ContainsAny(stamp, ` "`) {
			return Message{
				Time: stamp, Sent: marker == sentMarker, Text: nil,
			}, true
		}
	}

	return noMessage(), false
}
