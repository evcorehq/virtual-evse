//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package ocpplog_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/evcorehq/virtual-evse/internal/ocpplog"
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

func check(t *testing.T, log string) map[string]ocpplog.Result {
	t.Helper()

	frames, err := ocpplog.Parse(strings.NewReader(
		"t0: SYS> Connected \n\n" + log))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	results := map[string]ocpplog.Result{}
	for _, result := range ocpplog.Check(frames, ocpplog.Steps16()) {
		results[result.Step] = result
	}

	return results
}

func TestCheck_results(t *testing.T) {
	t.Parallel()

	results := check(t, boot+bootAccepted+start+startError+stop+stopAnswer)

	want := map[string]string{
		ocpplog.StepBoot:      "answered Accepted",
		ocpplog.StepAuthorize: "not sent",
		ocpplog.StepStart:     "sent, CALLERROR InternalError",
		ocpplog.StepMeter:     "not sent",
		ocpplog.StepStop:      "answered",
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
		!strings.HasPrefix(got.Detail, "sent, answer is not valid OCPP 1.6") {
		t.Errorf("boot: %v", got)
	}
}

func TestParse_malformed(t *testing.T) {
	t.Parallel()

	_, err := ocpplog.Parse(strings.NewReader(
		"t1: ChargePoint>CentralSystem Heartbeat\n[2, \"h\"\n"))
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
