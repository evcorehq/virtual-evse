// SPDX-License-Identifier: MIT

package ocpplog

import (
	"errors"
	"fmt"

	"github.com/evcorehq/virtual-evse/profile"
)

// ErrVersion is returned for an OCPP version whose session no check knows.
var ErrVersion = errors.New("ocpplog: no session check for this OCPP version")

// statusAccepted is the status that a step needs when it checks one.
const statusAccepted = "Accepted"

// session holds what differs between the OCPP versions.
type session struct {
	// parse reads one frame.
	parse func(text []byte) (Message, error)
	// isStep reports whether a request is the one of the step.
	isStep func(step string, call Message) bool
	// status reads the answer to a step, and returns the status that the step
	// checks, or "" for a step that checks none.
	status func(step string, payload []byte) (string, error)
	steps  []string
}

func sessionOf(version profile.Version) (session, error) {
	switch version {
	case profile.OCPP16:
		return session16(), nil
	case profile.OCPP21:
		return session21(), nil
	case profile.OCPP201:
		fallthrough
	default:
		return session{}, fmt.Errorf("%w: %s", ErrVersion, version)
	}
}

// Steps returns the steps of a full session of an OCPP version, in order.
func Steps(version profile.Version) ([]string, error) {
	rules, err := sessionOf(version)

	return rules.steps, err
}

// Result is the outcome of one step.
type Result struct {
	// Step is the name of the step, such as "StartTransaction".
	Step string
	// Passed is true when the station sent the request and the CSMS
	// answered it as the step needs.
	Passed bool
	// Detail says what was seen.
	Detail string
}

// Check returns the result of each step in the frames of a station that speaks
// version. A step passes when the station sent the request and the CSMS
// answered with a CALLRESULT whose payload is a valid response of that version,
// and accepts it: a status, where the response has one, is Accepted. When the
// station sent a request more than once, the first accepted answer counts.
func Check(
	frames []Frame,
	version profile.Version,
	steps []string,
) ([]Result, error) {
	rules, err := sessionOf(version)
	if err != nil {
		return nil, err
	}

	// An answer is found by the id of the request it answers. EVerest gives
	// each request a new UUID, so no two requests share one.
	answers := map[string]Message{}

	for _, frame := range frames {
		if !frame.Sent && (frame.Message.Kind == KindResult ||
			frame.Message.Kind == KindError) {
			answers[frame.Message.ID] = frame.Message
		}
	}

	results := make([]Result, len(steps))

	for i, step := range steps {
		results[i] = rules.checkStep(frames, answers, step)
	}

	return results, nil
}

func (s session) checkStep(
	frames []Frame,
	answers map[string]Message,
	step string,
) Result {
	result := Result{Step: step, Passed: false, Detail: "not sent"}

	for _, frame := range frames {
		isCall := frame.Sent && frame.Message.Kind == KindCall
		if !isCall || !s.isStep(step, frame.Message) {
			continue
		}

		result = s.judge(step, frame.Message, answers)
		if result.Passed {
			break
		}
	}

	return result
}

// judge returns the result of one request of the step, by its answer.
func (s session) judge(
	step string,
	call Message,
	answers map[string]Message,
) Result {
	result := Result{Step: step, Passed: false, Detail: "sent, no answer"}

	answer, answered := answers[call.ID]
	if !answered {
		return result
	}

	return s.judgeAnswer(step, answer)
}

// judgeAnswer returns the result of the answer to a request of the step.
func (s session) judgeAnswer(step string, answer Message) Result {
	result := Result{Step: step, Passed: false, Detail: ""}

	if answer.Kind == KindError {
		result.Detail = "sent, CALLERROR " + answer.ErrorCode

		return result
	}

	status, err := s.status(step, answer.Payload)

	switch {
	case err != nil:
		result.Detail = "sent, answer is not valid: " + err.Error()
	case status == "":
		result.Passed = true
		result.Detail = "answered"
	case status == statusAccepted:
		result.Passed = true
		result.Detail = "answered " + status
	default:
		result.Detail = "sent, answered " + status
	}

	return result
}

// String returns the result as one line.
func (r Result) String() string {
	mark := "FAIL"
	if r.Passed {
		mark = "pass"
	}

	return fmt.Sprintf("%-18s %s  %s", r.Step, mark, r.Detail)
}
