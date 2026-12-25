//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package ocpplog_test

import (
	"errors"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/internal/ocpplog"
	"github.com/evcorehq/virtual-evse/station"
)

func TestNames(t *testing.T) {
	t.Parallel()

	names := ocpplog.NewNames()

	// Both sides use the ID "7" at the same time.
	for _, test := range []struct {
		sent            bool
		text            string
		action, content string
	}{
		{true, `[2,"7","Heartbeat",{}]`, "Heartbeat", "{}"},
		{
			false, `[2,"7","Reset",{"type":"Soft"}]`,
			"Reset", `{"type":"Soft"}`,
		},
		{
			true, `[3,"7",{"status":"Accepted"}]`,
			"Reset", `{"status":"Accepted"}`,
		},
		{
			false, `[4,"7","InternalError","no clock",{}]`,
			"Heartbeat", "CALLERROR InternalError no clock",
		},
		{false, `[3,"8",{}]`, "", "{}"},
	} {
		got, err := names.Next(station.Message{
			Time: time.Time{}, Sent: test.sent, Text: test.text,
		})
		want := ocpplog.Named{Action: test.action, Content: test.content}

		if err != nil || got != want {
			t.Errorf("%s: got %+v, %v, want %+v", test.text, got, err, want)
		}
	}
}

func TestNames_malformed(t *testing.T) {
	t.Parallel()

	const text = "not OCPP"

	got, err := ocpplog.NewNames().Next(station.Message{
		Time: time.Time{}, Sent: true, Text: text,
	})
	if !errors.Is(err, ocpplog.ErrMalformed) || got.Content != text {
		t.Errorf("got %+v, %v, want the text and ErrMalformed", got, err)
	}
}
