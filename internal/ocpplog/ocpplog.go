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
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/evcorehq/ocpp16j"
)

// ErrMalformed is the error Parse wraps, with the ocpp16j error, when a
// frame in the log is not an OCPP-J 1.6 message.
var ErrMalformed = errors.New("ocpplog: malformed frame")

// The direction markers of a frame header line.
const (
	sentMarker     = ": ChargePoint>CentralSystem "
	receivedMarker = ": CentralSystem>ChargePoint "
)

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
	var parse parser

	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, maxLine)

	for scanner.Scan() {
		err := parse.line(scanner.Text())
		if err != nil {
			return nil, err
		}
	}

	err := scanner.Err()
	if err != nil {
		return nil, fmt.Errorf("ocpplog: %w", err)
	}

	err = parse.end()
	if err != nil {
		return nil, err
	}

	return parse.frames, nil
}

// maxLine bounds one log line.
const maxLine = 1 << 20

// parser collects the frames of a log, line by line.
type parser struct {
	frames  []Frame
	current *Frame
	body    bytes.Buffer
}

func (p *parser) line(line string) error {
	head, ok := headerOf(line)

	switch {
	case ok:
		err := p.end()
		p.current = &head

		return err
	case p.current == nil:
		return nil
	case strings.TrimSpace(line) == "" && p.body.String() != "":
		return p.end()
	default:
		_, _ = p.body.WriteString(line + "\n")

		return nil
	}
}

// end closes the frame being read, if any.
func (p *parser) end() error {
	if p.current == nil {
		return nil
	}

	raw := bytes.TrimSpace(p.body.Bytes())
	frame := *p.current

	p.current = nil

	message, err := ocpp16j.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w at %s: %w", ErrMalformed, frame.Time, err)
	}

	frame.Message = message
	p.frames = append(p.frames, frame)
	p.body.Reset()

	return nil
}

// headerOf returns the frame that a header line starts, without its
// Message;
// ok is false for any other line.
func headerOf(line string) (Frame, bool) {
	if before, _, found := strings.Cut(line, sentMarker); found {
		return Frame{Time: before, Sent: true, Message: nil}, true
	}

	if before, _, found := strings.Cut(line, receivedMarker); found {
		return Frame{Time: before, Sent: false, Message: nil}, true
	}

	return Frame{Time: "", Sent: false, Message: nil}, false
}
