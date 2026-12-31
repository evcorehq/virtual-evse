//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package ocpplog_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/internal/ocpplog"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/station"
)

const actionHeartbeat = "Heartbeat"

func TestNames(t *testing.T) {
	t.Parallel()

	names := ocpplog.NewNames(profile.OCPP16)

	// Both sides use the ID "7" at the same time.
	for _, test := range []struct {
		sent            bool
		text            string
		action, content string
	}{
		{true, `[2,"7","Heartbeat",{}]`, actionHeartbeat, "{}"},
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
		want := ocpplog.Named{
			Action: test.action, Content: test.content,
			IsAnswer: strings.HasPrefix(test.text, "[3") ||
				strings.HasPrefix(test.text, "[4"),
		}

		if err != nil || got != want {
			t.Errorf("%s: got %+v, %v, want %+v", test.text, got, err, want)
		}
	}
}

func TestNames_malformed(t *testing.T) {
	t.Parallel()

	const text = "not OCPP"

	got, err := ocpplog.NewNames(profile.OCPP16).Next(station.Message{
		Time: time.Time{}, Sent: true, Text: text,
	})
	if !errors.Is(err, ocpplog.ErrMalformed) || got.Content != text {
		t.Errorf("got %+v, %v, want the text and ErrMalformed", got, err)
	}
}

// OCPP 2.1 has two kinds of message that 1.6 does not have.
func TestNames_ocpp21(t *testing.T) {
	t.Parallel()

	const empty = `{}`

	names := ocpplog.NewNames(profile.OCPP21)

	for _, test := range []struct {
		text, action, content string
		sent                  bool
	}{
		{heartbeat, actionHeartbeat, empty, true},
		{emptyResult, actionHeartbeat, empty, false},
		{
			`[5,"1","InternalError","broken",{}]`, "",
			"CALLRESULTERROR InternalError broken", true,
		},
		{
			`[6,"2","NotifyPeriodicEventStream",{}]`,
			"NotifyPeriodicEventStream", empty, true,
		},
	} {
		got, err := names.Next(station.Message{
			Time: time.Time{}, Sent: test.sent, Text: test.text,
		})

		want := ocpplog.Named{
			Action: test.action, Content: test.content,
			IsAnswer: strings.HasPrefix(test.text, "[3") ||
				strings.HasPrefix(test.text, "[4"),
		}
		if err != nil || got != want {
			t.Errorf("%s: got %+v, %v, want %+v", test.text, got, err, want)
		}
	}
}
