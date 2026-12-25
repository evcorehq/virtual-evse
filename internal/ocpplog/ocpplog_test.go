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

const (
	boot = `t1: ChargePoint>CentralSystem BootNotification
[2, "b1", "BootNotification", {}]

`
	bootAccepted = `t2: CentralSystem>ChargePoint  BootNotificationResponse
[
  3,
  "b1",
  {"currentTime": "2026-12-21T18:00:00Z", "interval": 300,
   "status": "Accepted"}
]

`
	bootRejected = `t2: CentralSystem>ChargePoint  BootNotificationResponse
[3, "b1", {"currentTime": "2026-12-21T18:00:00Z", "interval": 300,
 "status": "Rejected"}]

`
	start = `t3: ChargePoint>CentralSystem StartTransaction
[2, "s1", "StartTransaction", {"idTag": "A"}]

`
	startError = `t4: CentralSystem>ChargePoint  CallError
[4, "s1", "InternalError", "", {}]

`
	stop = `t5: ChargePoint>CentralSystem StopTransaction
[2, "p1", "StopTransaction", {}]

`
	stopAnswer = `t6: CentralSystem>ChargePoint  StopTransactionResponse
[3, "p1", {}]
`
	bootInvalid = `t2: CentralSystem>ChargePoint  BootNotificationResponse
[3, "b1", {"status": "Accepted"}]

`
)

// session checks the whole session of a version.
func session(
	t *testing.T, frames []ocpplog.Frame, version profile.Version,
) []ocpplog.Result {
	t.Helper()

	steps, err := ocpplog.Steps(version)
	if err != nil {
		t.Fatal(err)
	}

	results, err := ocpplog.Check(frames, version, steps)
	if err != nil {
		t.Fatal(err)
	}

	return results
}

func check(t *testing.T, log string) map[string]ocpplog.Result {
	t.Helper()

	frames, err := ocpplog.Parse(strings.NewReader(
		"t0: SYS> Connected \n\n"+log), profile.OCPP16)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	results := map[string]ocpplog.Result{}
	for _, result := range session(t, frames, profile.OCPP16) {
		results[result.Step] = result
	}

	return results
}

func TestCheck_results(t *testing.T) {
	t.Parallel()

	results := check(t, boot+bootAccepted+start+startError+stop+stopAnswer)

	want := map[string]string{
		ocpplog.StepBoot:      "answered Accepted",
		ocpplog.StepAuthorize: notSent,
		ocpplog.StepStart:     "sent, CALLERROR InternalError",
		ocpplog.StepMeter:     notSent,
		ocpplog.StepStop:      answered,
	}
	for step, detail := range want {
		got := results[step]
		if got.Detail != detail {
			t.Errorf("%s: detail %q, want %q", step, got.Detail, detail)
		}

		passed := step == ocpplog.StepBoot || step == ocpplog.StepStop
		if got.Passed != passed {
			t.Errorf("%s: passed %v, want %v", step, got.Passed, passed)
		}
	}
}

func TestCheck_rejectedAndUnanswered(t *testing.T) {
	t.Parallel()

	results := check(t, boot+bootRejected+start)

	got := results[ocpplog.StepBoot]
	if got.Passed || got.Detail != "sent, answered Rejected" {
		t.Errorf("boot: %v", got)
	}

	got = results[ocpplog.StepStart]
	if got.Passed || got.Detail != "sent, no answer" {
		t.Errorf("start: %v", got)
	}
}

func TestCheck_invalidConfirmation(t *testing.T) {
	t.Parallel()

	got := check(t, boot+bootInvalid)[ocpplog.StepBoot]
	if got.Passed ||
		!strings.HasPrefix(got.Detail, "sent, answer is not valid") {
		t.Errorf("boot: %v", got)
	}
}

func TestParse_malformed(t *testing.T) {
	t.Parallel()

	_, err := ocpplog.Parse(strings.NewReader(
		"t1: ChargePoint>CentralSystem Heartbeat\n[2, \"h\"\n"),
		profile.OCPP16)
	if !errors.Is(err, ocpplog.ErrMalformed) {
		t.Errorf("got %v, want ErrMalformed", err)
	}
}

func TestResult_String(t *testing.T) {
	t.Parallel()

	result := ocpplog.Result{Step: "Authorize", Passed: true, Detail: "x"}

	got := result.String()
	if !strings.Contains(got, "pass") || !strings.HasPrefix(got, "Authorize") {
		t.Errorf("got %q", got)
	}
}

// OCPP 2.0.1 has no session check.
func TestVersionWithoutACheck(t *testing.T) {
	t.Parallel()

	_, parseErr := ocpplog.Parse(strings.NewReader(boot), profile.OCPP201)
	_, checkErr := ocpplog.Check(nil, profile.OCPP201, nil)
	_, stepsErr := ocpplog.Steps(profile.OCPP201)

	for _, err := range []error{parseErr, checkErr, stepsErr} {
		if !errors.Is(err, ocpplog.ErrVersion) {
			t.Errorf("error = %v, want ErrVersion", err)
		}
	}
}

const (
	notSent  = "not sent"
	answered = "answered"

	started21 = `t3: ChargePoint>CentralSystem TransactionEvent
[2, "s1", "TransactionEvent", {"eventType": "Started",
 "timestamp": "2026-12-25T18:00:00Z", "triggerReason": "CablePluggedIn",
 "seqNo": 0, "transactionInfo": {"transactionId": "T1"}}]

`
	ended21 = `t5: ChargePoint>CentralSystem TransactionEvent
[2, "e1", "TransactionEvent", {"eventType": "Ended",
 "timestamp": "2026-12-25T18:10:00Z", "triggerReason": "EVDeparted",
 "seqNo": 1, "transactionInfo": {"transactionId": "T1"},
 "meterValue": [{"timestamp": "2026-12-25T18:10:00Z",
  "sampledValue": [{"value": 5}]}]}]

`
	send21 = `t6: ChargePoint>CentralSystem NotifyPeriodicEventStream
[6, "n1", "NotifyPeriodicEventStream", {}]

`
)

// The steps of a transaction are TransactionEvents, and one with a meter
// value is the step MeterValues (OCPP 2.1 Part 2, E02, E06 and J02).
func TestCheck_session21(t *testing.T) {
	t.Parallel()

	log := boot + bootAccepted + started21 + `t4: CentralSystem>ChargePoint  R
[3, "s1", {"idTokenInfo": {"status": "Invalid"}}]

` + ended21 + send21 + `t7: CentralSystem>ChargePoint  R
[3, "e1", {}]

`

	frames, err := ocpplog.Parse(strings.NewReader(log), profile.OCPP21)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		ocpplog.StepBoot:      "answered Accepted",
		ocpplog.StepAuthorize: notSent,
		ocpplog.StepStarted:   "sent, answered Invalid",
		ocpplog.StepMeter:     answered,
		ocpplog.StepEnded:     answered,
	}
	for _, result := range session(t, frames, profile.OCPP21) {
		if result.Detail != want[result.Step] {
			t.Errorf("%s: detail %q, want %q",
				result.Step, result.Detail, want[result.Step])
		}
	}
}

func message(sent bool, seconds int, text string) station.Message {
	const day, month, year, midnight = 25, 12, 2026, 0

	return station.Message{
		Time: time.Date(year, month, day, midnight, midnight, seconds,
			midnight, time.UTC),
		Sent: sent, Text: text,
	}
}

func TestExchanges(t *testing.T) {
	t.Parallel()

	const (
		asked, answered = 1, 3
		transaction     = 7
		startCall       = `[2,"1","StartTransaction",{"connectorId":1,` +
			`"idTag":"A","meterStart":0,"timestamp":"2026-12-25T00:00:00Z"}]`
	)

	for name, test := range map[string]struct {
		call, answer string
		passed       bool
		transaction  int32
	}{
		"start": {
			startCall, `[3,"1",{"idTagInfo":{"status":"Accepted"},` +
				`"transactionId":7}]`, true, transaction,
		},
		"start refused": {
			startCall, `[3,"1",{"idTagInfo":{"status":"Blocked"},` +
				`"transactionId":7}]`, false, transaction,
		},
		"start with an error": {
			startCall, `[4,"1","InternalError","",{}]`, false,
			ocpplog.NoTransaction,
		},
		"stop": {
			`[2,"1","StopTransaction",{"meterStop":1,"timestamp":` +
				`"2026-12-25T00:00:00Z","transactionId":7}]`,
			`[3,"1",{}]`, true, transaction,
		},
		"heartbeat": {
			`[2,"1","Heartbeat",{}]`, `[3,"1",{}]`, true,
			ocpplog.NoTransaction,
		},
		"heartbeat with an error": {
			`[2,"1","Heartbeat",{}]`, `[4,"1","InternalError","",{}]`, false,
			ocpplog.NoTransaction,
		},
	} {
		pairs := ocpplog.NewExchanges()

		_, complete, err := pairs.Next(message(true, asked, test.call))
		if complete || err != nil {
			t.Errorf("%s: a request alone: %t, %v", name, complete, err)
		}

		got, complete, err := pairs.Next(message(false, answered, test.answer))
		if !complete || err != nil || got.Passed != test.passed ||
			got.TransactionID != test.transaction ||
			got.Took != (answered-asked)*time.Second {
			t.Errorf("%s: %+v, %t, %v", name, got, complete, err)
		}
	}
}

func TestExchanges_noExchange(t *testing.T) {
	t.Parallel()

	const now = 1

	pairs := ocpplog.NewExchanges()

	for _, msg := range []station.Message{
		message(false, now, `[2,"1","Reset",{"type":"Soft"}]`),
		message(true, now, `[3,"1",{"status":"Accepted"}]`),
		message(false, now, `[3,"unknown",{}]`),
	} {
		_, complete, err := pairs.Next(msg)
		if complete || err != nil {
			t.Errorf("%s: %t, %v", msg.Text, complete, err)
		}
	}

	_, _, err := pairs.Next(message(true, now, "[]"))
	if !errors.Is(err, ocpplog.ErrMalformed) {
		t.Errorf("no OCPP-J message: %v, want ErrMalformed", err)
	}
}
