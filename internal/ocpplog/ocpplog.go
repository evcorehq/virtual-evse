// SPDX-License-Identifier: MIT

// Package ocpplog reads the OCPP message log that EVerest writes for a
// station (OCPPmulti MessageLogPath, format "log"; see render.OCPPLogDir)
// and checks the OCPP 1.6, 2.0.1 or 2.1 session in it.
//
// The log is EVerest's record of the frames it sent and received, so the
// checks see the station's side of the connection: what the CSMS answered.
package ocpplog

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/evcorehq/virtual-evse/internal/ocppfile"
	"github.com/evcorehq/virtual-evse/profile"
)

// ErrMalformed is the error Parse wraps when a frame in the log is not an
// OCPP-J message of the version of the station.
var ErrMalformed = errors.New("ocpplog: malformed frame")

// Frame is one OCPP-J message in the log.
type Frame struct {
	// Sent is true for a frame the station sent, false for one it received.
	Sent bool
	// Message is the message in the frame.
	Message Message
}

// Kind is what a [Message] is.
type Kind int

// The kinds of message that a check tells apart.
const (
	// KindOther is a message that no check needs, such as a SEND.
	KindOther Kind = iota
	// KindCall is a request.
	KindCall
	// KindResult is the answer to a request.
	KindResult
	// KindError is the refusal of a request.
	KindError
	// KindResultError is the refusal of an answer (OCPP 2.1 only).
	KindResultError
)

// Message is an OCPP-J message of one of the versions.
type Message struct {
	// ID ties an answer to its request.
	ID string
	// Action is the action of a request or of a SEND.
	Action string
	// ErrorCode and ErrorText are the code and the description of a refusal.
	ErrorCode, ErrorText string
	// Payload is the payload of a request, of a SEND or of an answer.
	Payload json.RawMessage
	Kind    Kind
}

// Parse reads the log of a station that speaks version, and returns its frames
// in order. Lines that are not frames, such as "SYS> Connected", are skipped.
// An error that wraps [ErrMalformed] names the frames that are not valid, and
// comes with all the others.
func Parse(log io.Reader, version profile.Version) ([]Frame, error) {
	rules, err := sessionOf(version)
	if err != nil {
		return nil, err
	}

	messages, err := split(log)
	if err != nil {
		return nil, err
	}

	var (
		frames    []Frame
		malformed []error
	)

	for _, msg := range messages {
		message, err := rules.parse(msg.Text)
		if err != nil {
			malformed = append(malformed, fmt.Errorf("%w at %s: %w",
				ErrMalformed, msg.Time, err))

			continue
		}

		frames = append(frames, Frame{Sent: msg.Sent, Message: message})
	}

	return frames, errors.Join(malformed...)
}

// split returns the messages of a log.
func split(r io.Reader) ([]ocppfile.Message, error) {
	var messages []ocppfile.Message

	splitter := ocppfile.NewSplitter()
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, maxLine)

	for scanner.Scan() {
		msg, complete := splitter.Line(scanner.Text())
		if complete {
			messages = append(messages, msg)
		}
	}

	err := scanner.Err()
	if err != nil {
		return nil, fmt.Errorf("ocpplog: %w", err)
	}

	msg, complete := splitter.End()
	if complete {
		messages = append(messages, msg)
	}

	return messages, nil
}

// maxLine bounds one log line.
const maxLine = 1 << 20
