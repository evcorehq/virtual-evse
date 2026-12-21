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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// ErrMalformed is the error Parse wraps when a frame in the log is not a
// JSON array.
var ErrMalformed = errors.New("ocpplog: malformed frame")

// The direction markers of a frame header line.
const (
	sentMarker     = ": ChargePoint>CentralSystem "
	receivedMarker = ": CentralSystem>ChargePoint "
)

// The OCPP-J message type numbers (OCPP-J 1.6, section 4.1.3).
const (
	typeCall       = 2
	typeCallResult = 3
	typeCallError  = 4
)

// Frame is one OCPP-J message in the log.
type Frame struct {
	// Time is the time stamp EVerest wrote, as written.
	Time string
	// Sent is true for a frame the station sent, false for one it received.
	Sent bool
	// Raw is the frame, an OCPP-J JSON array.
	Raw json.RawMessage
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

	var probe []json.RawMessage

	err := json.Unmarshal(raw, &probe)
	if err != nil {
		return fmt.Errorf("%w at %s: %w", ErrMalformed, frame.Time, err)
	}

	frame.Raw = append(json.RawMessage(nil), raw...)
	p.frames = append(p.frames, frame)
	p.body.Reset()

	return nil
}

// headerOf returns the frame that a header line starts, without its Raw;
// ok is false for any other line.
func headerOf(line string) (Frame, bool) {
	if before, _, found := strings.Cut(line, sentMarker); found {
		return Frame{Time: before, Sent: true, Raw: nil}, true
	}

	if before, _, found := strings.Cut(line, receivedMarker); found {
		return Frame{Time: before, Sent: false, Raw: nil}, true
	}

	return Frame{Time: "", Sent: false, Raw: nil}, false
}
