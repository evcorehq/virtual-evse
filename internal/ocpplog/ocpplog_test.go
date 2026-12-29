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

const oneTime = 1

const callError = `[4,"1","InternalError","",{}]`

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

// A step needs a request of the station and an answer of the CSMS. The same
// messages the other way round are not a session.
func TestCheck_directions(t *testing.T) {
	t.Parallel()

	const (
		toCSMS    = "ChargePoint>CentralSystem"
		toStation = "CentralSystem>ChargePoint"
	)

	turn := func(log, from, to string) string {
		return strings.Replace(log, from, to, oneTime)
	}

	for log, want := range map[string]string{
		turn(stop, toCSMS, toStation) + stopAnswer: notSent,
		stop + turn(stopAnswer, toStation, toCSMS): "sent, no answer",
	} {
		got := check(t, log)[ocpplog.StepStop]
		if got.Passed || got.Detail != want {
			t.Errorf("got %v, want %q", got, want)
		}
	}
}

// The frames that are valid come with the error.
func TestParse_malformed(t *testing.T) {
	t.Parallel()

	frames, err := ocpplog.Parse(strings.NewReader(
		"t1: ChargePoint>CentralSystem Heartbeat\n[2, \"h\"\n\n"+stop),
		profile.OCPP16)
	if !errors.Is(err, ocpplog.ErrMalformed) || len(frames) != oneTime {
		t.Errorf("got %v and %v, want ErrMalformed and one frame", err,
			frames)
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

func TestVersionWithoutACheck(t *testing.T) {
	t.Parallel()

	const unknown, second = profile.Version("3"), 1

	msg := message(true, second, heartbeat)

	_, parseErr := ocpplog.Parse(strings.NewReader(boot), unknown)
	_, checkErr := ocpplog.Check(nil, unknown, nil)
	_, stepsErr := ocpplog.Steps(unknown)
	_, namesErr := ocpplog.NewNames(unknown).Next(msg)
	_, _, pairsErr := ocpplog.NewExchanges(unknown).Next(msg)

	for _, err := range []error{
		parseErr, checkErr, stepsErr, namesErr, pairsErr,
	} {
		if !errors.Is(err, ocpplog.ErrVersion) {
			t.Errorf("error = %v, want ErrVersion", err)
		}
	}
}

const (
	notSent     = "not sent"
	heartbeat   = `[2,"1","Heartbeat",{}]`
	emptyResult = `[3,"1",{}]`
	answered    = "answered"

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
func TestCheck_session2(t *testing.T) {
	t.Parallel()

	for version, extra := range map[profile.Version]string{
		profile.OCPP201: "", profile.OCPP21: send21,
	} {
		checkSession2(t, version, extra)
	}
}

func checkSession2(t *testing.T, version profile.Version, extra string) {
	t.Helper()

	log := boot + bootAccepted + started21 + `t4: CentralSystem>ChargePoint  R
[3, "s1", {"idTokenInfo": {"status": "Invalid"}}]

` + ended21 + extra + `t7: CentralSystem>ChargePoint  R
[3, "e1", {"idTokenInfo": {"status": "Invalid"}}]

`

	frames, err := ocpplog.Parse(strings.NewReader(log), version)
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

	results := session(t, frames, version)
	if len(results) != len(want) {
		t.Errorf("%s: %d results, want %d", version, len(results), len(want))
	}

	for _, result := range results {
		if result.Detail != want[result.Step] {
			t.Errorf("%s %s: detail %q, want %q", version,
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
		transaction     = "7"
		startCall       = `[2,"1","StartTransaction",{"connectorId":1,` +
			`"idTag":"A","meterStart":0,"timestamp":"2026-12-25T00:00:00Z"}]`
	)

	for name, test := range map[string]struct {
		call, answer string
		passed       bool
		transaction  string
		phase        ocpplog.Phase
	}{
		"start": {
			startCall, `[3,"1",{"idTagInfo":{"status":"Accepted"},` +
				`"transactionId":7}]`, true, transaction,
			ocpplog.PhaseStarted,
		},
		"start refused": {
			startCall, `[3,"1",{"idTagInfo":{"status":"Blocked"},` +
				`"transactionId":7}]`, false, transaction,
			ocpplog.PhaseStartRefused,
		},
		"start with an error": {
			startCall, callError, false, "",
			ocpplog.PhaseStarted,
		},
		"stop": {
			`[2,"1","StopTransaction",{"meterStop":1,"timestamp":` +
				`"2026-12-25T00:00:00Z","transactionId":7}]`,
			emptyResult, true, transaction, ocpplog.PhaseEnded,
		},
		"heartbeat": {
			heartbeat, emptyResult, true, "",
			ocpplog.PhaseNone,
		},
		"heartbeat with an error": {
			heartbeat, callError, false,
			"", ocpplog.PhaseNone,
		},
	} {
		pairs := ocpplog.NewExchanges(profile.OCPP16)

		_, complete, err := pairs.Next(message(true, asked, test.call))
		if complete || err != nil {
			t.Errorf("%s: a request alone: %t, %v", name, complete, err)
		}

		got, complete, err := pairs.Next(message(false, answered, test.answer))
		if !complete || err != nil || got.Passed != test.passed ||
			got.TransactionID != test.transaction || got.Phase != test.phase ||
			got.Took != (answered-asked)*time.Second {
			t.Errorf("%s: %+v, %t, %v", name, got, complete, err)
		}
	}
}

func TestExchanges_noExchange(t *testing.T) {
	t.Parallel()

	const now = 1

	pairs := ocpplog.NewExchanges(profile.OCPP16)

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

// In OCPP 2.0.1 and 2.1 the TransactionEvents tell when a transaction starts
// and ends, and a CSMS can refuse the token of one that runs (E05).
func TestExchanges_transactionEvent(t *testing.T) {
	t.Parallel()

	const (
		accepted = `[3,"1",{"idTokenInfo":{"status":"Accepted"}}]`
		blocked  = `[3,"1",{"idTokenInfo":{"status":"Blocked"}}]`
		broken   = callError

		started, updated, ended = "Started", "Updated", "Ended"

		second = 1
	)

	for _, test := range []struct {
		event, answer string
		passed        bool
		phase         ocpplog.Phase
	}{
		{started, accepted, true, ocpplog.PhaseStarted},
		{started, blocked, false, ocpplog.PhaseStartRefused},
		{started, broken, false, ocpplog.PhaseStarted},
		{updated, emptyResult, true, ocpplog.PhaseNone},
		{updated, blocked, false, ocpplog.PhaseRefused},
		{updated, broken, false, ocpplog.PhaseNone},
		{ended, emptyResult, true, ocpplog.PhaseEnded},
		{ended, blocked, true, ocpplog.PhaseEnded},
		{ended, broken, false, ocpplog.PhaseEnded},
	} {
		for _, version := range []profile.Version{
			profile.OCPP201, profile.OCPP21,
		} {
			pairs := ocpplog.NewExchanges(version)
			_, _, _ = pairs.Next(message(true, second, `[2,"1",`+
				`"TransactionEvent",{"eventType":"`+test.event+`",`+
				`"timestamp":"2026-12-25T18:00:00Z","seqNo":0,`+
				`"triggerReason":"Authorized",`+
				`"transactionInfo":{"transactionId":"T1"}}]`))

			got, _, err := pairs.Next(message(false, second, test.answer))
			if err != nil || got.Passed != test.passed ||
				got.Phase != test.phase || got.TransactionID != "T1" ||
				got.Action != ocpplog.ActionTransactionEvent {
				t.Errorf("%s, %s, %s: %+v, %v", version, test.event,
					test.answer, got, err)
			}
		}
	}
}

// No text of a station or of a CSMS breaks the pairing. A refusal never
// passes.
func FuzzExchanges(f *testing.F) {
	const event = `[2,"1","TransactionEvent",{"eventType":"Started",` +
		`"timestamp":"2026-12-25T18:00:00Z","seqNo":0,` +
		`"triggerReason":"Authorized",` +
		`"transactionInfo":{"transactionId":"T1"}}]`

	f.Add(event, `[3,"1",{"idTokenInfo":{"status":"Accepted"}}]`)
	f.Add(event, `[3,"1",{"idTokenInfo":{"status":"Blocked"}}]`)
	f.Add(event, `[3,"1",{"idTokenInfo":1}]`)
	f.Add(event, callError)
	f.Add(`[2,"1","TransactionEvent",{"eventType":"Never"}]`, `[3,"1",{}]`)
	f.Add(`[2,"1","StartTransaction",{"connectorId":1,"idTag":"A",`+
		`"meterStart":0,"timestamp":"2026-12-25T18:00:00Z"}]`,
		`[3,"1",{"idTagInfo":{"status":"Blocked"},"transactionId":7}]`)
	f.Add(`[6,"1","NotifyPeriodicEventStream",{}]`, `[2,`)
	f.Add(``, `null`)

	f.Fuzz(func(t *testing.T, call, answer string) {
		for _, version := range []profile.Version{
			profile.OCPP16, profile.OCPP201, profile.OCPP21,
		} {
			checkPair(t, version, call, answer)
		}
	})
}

func checkPair(
	t *testing.T, version profile.Version, call, answer string,
) {
	t.Helper()

	const second = 1

	pairs := ocpplog.NewExchanges(version)

	_, _, asked := pairs.Next(message(true, second, call))
	got, _, answered := pairs.Next(message(false, second, answer))

	for _, err := range []error{asked, answered} {
		if err != nil && !errors.Is(err, ocpplog.ErrMalformed) {
			t.Errorf("%s: %v", version, err)
		}
	}

	if got.Passed && (got.Phase == ocpplog.PhaseRefused ||
		got.Phase == ocpplog.PhaseStartRefused) {
		t.Errorf("%s: a refusal passes: %+v", version, got)
	}
}
