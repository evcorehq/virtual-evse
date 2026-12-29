//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package ocppfile_test

import (
	"testing"

	"github.com/evcorehq/virtual-evse/internal/ocppfile"
)

func TestSplitter_headerWithoutABody(t *testing.T) {
	t.Parallel()

	split := ocppfile.NewSplitter()

	_, complete := split.Line("t1: ChargePoint>CentralSystem Heartbeat ")
	if complete {
		t.Error("a header alone is no message")
	}

	_, complete = split.Line("t2: CentralSystem>ChargePoint  Response")
	if complete {
		t.Error("a header without a body is no message")
	}

	_, _ = split.Line(`["x"]`)

	var msg ocppfile.Message

	msg, complete = split.End()
	if !complete || msg.Time != "t2" || msg.Sent ||
		string(msg.Text) != `["x"]` {
		t.Errorf("got %+v, %t", msg, complete)
	}
}

// A message can quote the text of a header.
func TestSplitter_headerInsideAMessage(t *testing.T) {
	t.Parallel()

	const text = `["x: ChargePoint>CentralSystem y"]`

	split := ocppfile.NewSplitter()

	_, _ = split.Line("t1: CentralSystem>ChargePoint DataTransfer")
	_, _ = split.Line(text)

	msg, complete := split.Line("")
	if !complete || msg.Time != "t1" || string(msg.Text) != text {
		t.Errorf("got %+v, %t, want %s", msg, complete, text)
	}
}
