// SPDX-License-Identifier: MIT

package ocpplog

import (
	"encoding/json"
	"fmt"
)

// The steps of an OCPP 1.6 session, in order. Each is a request the
// station sends (OCPP 1.6, chapter 6).
const (
	StepBoot      = "BootNotification"
	StepAuthorize = "Authorize"
	StepStart     = "StartTransaction"
	StepMeter     = "MeterValues"
	StepStop      = "StopTransaction"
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
// that accepts it: status Accepted for BootNotification, idTagInfo status
// Accepted for Authorize and StartTransaction, any CALLRESULT for
// MeterValues and StopTransaction. When the station sent a request more
// than once, the first accepted answer counts.
func Check(frames []Frame, steps []string) []Result {
	answers := map[string]frameParts{}

	for _, frame := range frames {
		parts, ok := partsOf(frame.Raw)
		if ok && !frame.Sent && parts.kind != typeCall {
			answers[parts.id] = parts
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
	answers map[string]frameParts,
	step string,
) Result {
	result := Result{Step: step, Passed: false, Detail: "not sent"}

	for _, frame := range frames {
		parts, ok := partsOf(frame.Raw)
		if !ok || !frame.Sent || parts.kind != typeCall ||
			parts.action != step {
			continue
		}

		answer, found := answers[parts.id]

		result = judge(step, answer, found)
		if result.Passed {
			return result
		}
	}

	return result
}

// judge returns the result of one request of the step and its answer.
func judge(step string, answer frameParts, found bool) Result {
	result := Result{Step: step, Passed: false, Detail: ""}

	switch {
	case !found:
		result.Detail = "sent, no answer"
	case answer.kind == typeCallError:
		result.Detail = "sent, CALLERROR " + answer.action
	default:
		status := statusOf(step, answer.payload)
		result.Passed = accepts(step, status)

		result.Detail = "sent, answered " + status
		if result.Passed {
			result.Detail = answerText(status)
		}
	}

	return result
}

// accepts reports whether status is the answer the step needs.
func accepts(step, status string) bool {
	switch step {
	case StepBoot, StepAuthorize, StepStart:
		return status == "Accepted"
	default:
		return true
	}
}

func answerText(status string) string {
	if status == "" {
		return "answered"
	}

	return "answered " + status
}

// statusOf returns the status in a CALLRESULT payload: "status" for
// BootNotification, "idTagInfo.status" for the others that have one.
func statusOf(step string, payload json.RawMessage) string {
	var body statusBody

	if step != StepBoot {
		var outer struct {
			IDTagInfo json.RawMessage `json:"idTagInfo"`
		}

		if json.Unmarshal(payload, &outer) != nil {
			return ""
		}

		payload = outer.IDTagInfo
	}

	if json.Unmarshal(payload, &body) != nil {
		return ""
	}

	return body.Status
}

// statusBody is an object with a status field.
type statusBody struct {
	Status string `json:"status"`
}

// frameParts are the fields of an OCPP-J frame that Check uses. For a
// CALLERROR, action holds the error code.
type frameParts struct {
	kind    int
	id      string
	action  string
	payload json.RawMessage
}

// The positions in an OCPP-J frame (OCPP-J 1.6, section 4.2): type, id,
// then action and payload (CALL), payload (CALLRESULT), or error code
// (CALLERROR).
const (
	posType = iota
	posID
	posThird
	posFourth
	callItems
)

// partsOf splits an OCPP-J frame.
func partsOf(raw json.RawMessage) (frameParts, bool) {
	var (
		parts frameParts
		items []json.RawMessage
	)

	err := json.Unmarshal(raw, &items)
	if err != nil || len(items) < posFourth ||
		json.Unmarshal(items[posType], &parts.kind) != nil ||
		json.Unmarshal(items[posID], &parts.id) != nil {
		return parts, false
	}

	switch parts.kind {
	case typeCall:
		if len(items) < callItems {
			return parts, false
		}

		parts.payload = items[posFourth]

		return parts, json.Unmarshal(items[posThird], &parts.action) == nil
	case typeCallResult:
		parts.payload = items[posThird]

		return parts, true
	case typeCallError:
		return parts, json.Unmarshal(items[posThird], &parts.action) == nil
	default:
		return parts, false
	}
}

// String returns the result as one line.
func (r Result) String() string {
	mark := "FAIL"
	if r.Passed {
		mark = "pass"
	}

	return fmt.Sprintf("%-17s %s  %s", r.Step, mark, r.Detail)
}
