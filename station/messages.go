// SPDX-License-Identifier: MIT

package station

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"time"

	"github.com/evcorehq/virtual-evse/internal/ocppfile"
	"github.com/evcorehq/virtual-evse/render"
)

// Message is one OCPP-J message of the station.
type Message struct {
	// Time is when EVerest logged the message. It is the zero time when
	// the log holds no RFC 3339 time stamp.
	Time time.Time
	// Sent is true for a message the station sent, false for one it
	// received.
	Sent bool
	// Text is the OCPP-J message as compact JSON.
	Text string
}

// Messages streams the OCPP-J messages of the station, all of them since
// [Station.Start], until ctx ends or the station stops; then the channel
// closes. A reboot does not end it. The station reads them from the log
// that EVerest writes, so a message arrives a fraction of a second late;
// Message.Time is exact.
func (s *Station) Messages(ctx context.Context) (<-chan Message, error) {
	s.mu.Lock()
	over, earlier := s.over, s.earlier
	s.mu.Unlock()

	if over == nil {
		return nil, ErrNotRunning
	}

	ctx, cancel := context.WithCancel(ctx)
	out := make(chan Message)

	go func() {
		select {
		case <-over:
		case <-ctx.Done():
		}

		cancel()
	}()

	go func() {
		defer close(out)
		defer cancel()

		ocppfile.Follow(ctx, s.logDir(), earlier,
			func(msg ocppfile.Message) bool {
				select {
				case out <- messageOf(msg):
					return true
				case <-ctx.Done():
					return false
				}
			})
	}()

	return out, nil
}

func (s *Station) logDir() string {
	return filepath.Join(s.cfg.Dir, render.OCPPLogDir)
}

func messageOf(msg ocppfile.Message) Message {
	stamp, err := time.Parse(time.RFC3339Nano, msg.Time)
	if err != nil {
		stamp = time.Time{}
	}

	var text bytes.Buffer

	err = json.Compact(&text, msg.Text)
	if err != nil { // not JSON: pass it on as it is
		return Message{Time: stamp, Sent: msg.Sent, Text: string(msg.Text)}
	}

	return Message{Time: stamp, Sent: msg.Sent, Text: text.String()}
}
