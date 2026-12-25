// SPDX-License-Identifier: MIT

// Package ocpplog reads the OCPP message log that EVerest writes for a
// station (OCPPmulti MessageLogPath, format "log"; see render.OCPPLogDir)
// and checks the OCPP 1.6 session in it.
//
// The log is EVerest's record of the frames it sent and received, so the
// checks see the station's side of the connection: what the CSMS answered.
// Phase 4 of the roadmap replaces it with the OCPP recorder.
package ocpplog

import (
	"bufio"
	"errors"
	"fmt"
	"io"

	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/virtual-evse/internal/ocppfile"
)

// ErrMalformed is the error Parse wraps, with the ocpp16j error, when a
// frame in the log is not an OCPP-J 1.6 message.
var ErrMalformed = errors.New("ocpplog: malformed frame")

// Frame is one OCPP-J message in the log.
type Frame struct {
	// Time is the time stamp EVerest wrote, as written.
	Time string
	// Sent is true for a frame the station sent, false for one it received.
	Sent bool
	// Message is the frame, read with ocpp16j.Parse: an ocpp16j.Call,
	// CallResult or CallError.
	Message ocpp16j.Message
}

// Parse reads a log and returns its frames in order. Lines that are not
// frames, such as "SYS> Connected", are skipped.
func Parse(r io.Reader) ([]Frame, error) {
	messages, err := split(r)
	if err != nil {
		return nil, err
	}

	frames := make([]Frame, len(messages))

	for index, msg := range messages {
		message, err := ocpp16j.Parse(msg.Text)
		if err != nil {
			return nil, fmt.Errorf("%w at %s: %w", ErrMalformed, msg.Time,
				err)
		}

		frames[index] = Frame{
			Time: msg.Time, Sent: msg.Sent, Message: message,
		}
	}

	return frames, nil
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
