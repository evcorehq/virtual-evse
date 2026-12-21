// SPDX-License-Identifier: MIT

package ocpplog

import (
	"fmt"

	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocpp16messages/authorize"
	"github.com/evcorehq/ocpp16messages/bootnotification"
	"github.com/evcorehq/ocpp16messages/metervalues"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	"github.com/evcorehq/ocpp16messages/stoptransaction"
	types "github.com/evcorehq/ocpp16types"
)

// The steps of an OCPP 1.6 session, in order. Each is the Action of a
// request the station sends (OCPP 1.6, chapter 6).
const (
	StepBoot      = string(ocpp16j.ActionBootNotification)
	StepAuthorize = string(ocpp16j.ActionAuthorize)
	StepStart     = string(ocpp16j.ActionStartTransaction)
	StepMeter     = string(ocpp16j.ActionMeterValues)
	StepStop      = string(ocpp16j.ActionStopTransaction)
)

// Steps16 returns the steps of a full OCPP 1.6 session, in order.
func Steps16() []string {
	return []string{StepBoot, StepAuthorize, StepStart, StepMeter, StepStop}
}

// Result is the outcome of one step.
type Result struct {
	// Step is the action, such as "StartTransaction".
	Step string
	// Passed is true when the station sent the request and the CSMS
	// answered it as the step needs.
	Passed bool
	// Detail says what was seen.
	Detail string
}

// Check returns the result of each step in the frames. A step passes when
// the station sent the request and the CSMS answered with a CALLRESULT
// whose payload is a valid OCPP 1.6 confirmation of that action (read with
// ocpp16j.DecodePayload) and accepts it: RegistrationStatus Accepted for
// BootNotification, AuthorizationStatus Accepted in idTagInfo for
// Authorize and StartTransaction. MeterValues and StopTransaction need only
// a valid confirmation. When the station sent a request more than once,
// the first accepted answer counts.
func Check(frames []Frame, steps []string) []Result {
	// An answer is found by the UniqueId of the Call it answers. EVerest
	// gives each Call a new UUID, so no two Calls share one.
	answers := map[string]ocpp16j.Message{}

	for _, frame := range frames {
		_, isCall := frame.Message.(ocpp16j.Call)
		if !frame.Sent && !isCall {
			answers[frame.Message.UniqueId().Value()] = frame.Message
		}
	}

	results := make([]Result, len(steps))

	for i, step := range steps {
		results[i] = checkStep(frames, answers, step)
	}

	return results
}

func checkStep(
	frames []Frame,
	answers map[string]ocpp16j.Message,
	step string,
) Result {
	result := Result{Step: step, Passed: false, Detail: "not sent"}

	for _, frame := range frames {
		call, isCall := frame.Message.(ocpp16j.Call)
		if !frame.Sent || !isCall || string(call.Action()) != step {
			continue
		}

		// A missing answer is nil, which judge reports as no answer.
		result = judge(step, answers[call.UniqueId().Value()])
		if result.Passed {
			return result
		}
	}

	return result
}

// judge returns the result of one request of the step and its answer,
// nil when the CSMS did not answer.
func judge(step string, answer ocpp16j.Message) Result {
	result := Result{Step: step, Passed: false, Detail: "sent, no answer"}

	switch message := answer.(type) {
	case nil:
		// No answer: the detail above stands.
	case ocpp16j.CallError:
		result.Detail = "sent, CALLERROR " + message.ErrorCode().String()
	case ocpp16j.CallResult:
		status, err := statusOf(step, message)

		switch {
		case err != nil:
			result.Detail = "sent, answer is not valid OCPP 1.6: " +
				err.Error()
		case status == "":
			result.Passed = true
			result.Detail = "answered"
		default:
			result.Passed = status == acceptedStatus(step)
			result.Detail = "sent, answered " + status

			if result.Passed {
				result.Detail = "answered " + status
			}
		}
	default:
		result.Detail = "sent, answered with a Call"
	}

	return result
}

// acceptedStatus returns the status value that the step needs:
// RegistrationStatus Accepted for BootNotification, AuthorizationStatus
// Accepted for the others that check one.
func acceptedStatus(step string) string {
	if step == StepBoot {
		return types.RegistrationStatusAccepted.String()
	}

	return types.AuthorizationStatusAccepted.String()
}

// statusOf decodes the confirmation of the step and returns the status the
// step checks, or "" for a step that checks none.
func statusOf(step string, answer ocpp16j.CallResult) (string, error) {
	payload := answer.Payload()

	var (
		status string
		err    error
	)

	switch step {
	case StepBoot:
		var conf bootnotification.Conf

		conf, err = ocpp16j.DecodePayload[bootnotification.Conf](payload)
		status = conf.Status().String()
	case StepAuthorize:
		var conf authorize.Conf

		conf, err = ocpp16j.DecodePayload[authorize.Conf](payload)
		status = conf.IdTagInfo().Status().String()
	case StepStart:
		var conf starttransaction.Conf

		conf, err = ocpp16j.DecodePayload[starttransaction.Conf](payload)
		status = conf.IdTagInfo().Status().String()
	case StepMeter:
		_, err = ocpp16j.DecodePayload[metervalues.Conf](payload)
	case StepStop:
		_, err = ocpp16j.DecodePayload[stoptransaction.Conf](payload)
	default:
		err = fmt.Errorf("%w: unknown step %q", ErrMalformed, step)
	}

	if err != nil {
		return "", fmt.Errorf("%s: %w", step, err)
	}

	return status, nil
}

// String returns the result as one line.
func (r Result) String() string {
	mark := "FAIL"
	if r.Passed {
		mark = "pass"
	}

	return fmt.Sprintf("%-17s %s  %s", r.Step, mark, r.Detail)
}
