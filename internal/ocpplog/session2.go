// SPDX-License-Identifier: MIT

package ocpplog

import (
	"fmt"
)

// The steps of an OCPP 2.0.1 or 2.1 session that OCPP 1.6 does not have. Each
// is a TransactionEventRequest (Part 2 of both versions, use cases E02 and
// E06). The step MeterValues is one that carries a meter value (use case J02).
const (
	StepStarted = "TransactionStarted"
	StepEnded   = "TransactionEnded"
)

// StepUpdated is a TransactionEventRequest during the transaction.
const StepUpdated = "TransactionUpdated"

// ActionTransactionEvent is the action that reports a transaction in OCPP
// 2.0.1 and 2.1.
const ActionTransactionEvent = "TransactionEvent"

const none = 0

// event is what the checks need of a TransactionEventRequest.
type event struct {
	// step is StepStarted, StepUpdated or StepEnded.
	step          string
	transactionID string
	hasMeterValue bool
}

// decoders reads the payloads of OCPP 2.0.1 or 2.1.
type decoders struct {
	event func(payload []byte) (event, error)
	// These return the status in a response, or "" when it has none.
	boot, authorize, transaction func(payload []byte) (string, error)
}

// session2 returns the rules that OCPP 2.0.1 and 2.1 share.
func session2(
	parse func(text []byte) (Message, error),
	read decoders,
) session {
	return session{
		parse:  parse,
		isStep: read.isStep,
		status: read.status,
		trace:  read.trace,
		steps: []string{
			StepBoot, StepAuthorize, StepStarted, StepMeter, StepEnded,
		},
	}
}

func (d decoders) isStep(step string, call Message) bool {
	if step == StepBoot || step == StepAuthorize {
		return call.Action == step
	}

	if call.Action != ActionTransactionEvent {
		return false
	}

	sent, err := d.event(call.Payload)
	if err != nil {
		return false
	}

	if step == StepMeter {
		return sent.hasMeterValue
	}

	return sent.step == step
}

// status returns RegistrationStatusEnumType for BootNotification, and
// AuthorizationStatusEnumType of idTokenInfo for the others. The CSMS leaves
// idTokenInfo out of the response to an event without an idToken. The end of
// a transaction needs no status: the transaction is over either way. Meter
// values need only an answer.
func (d decoders) status(step string, payload []byte) (string, error) {
	read := d.transaction

	switch step {
	case StepBoot:
		read = d.boot
	case StepAuthorize:
		read = d.authorize
	default:
	}

	status, err := read(payload)
	if err != nil {
		return "", fmt.Errorf("%s: %w", step, err)
	}

	if step == StepEnded || step == StepMeter {
		return "", nil
	}

	return status, nil
}

// trace follows a transaction through its events. A CSMS can also refuse the
// token of a transaction that runs (use case E05).
func (d decoders) trace(call, answer Message) trace {
	if call.Action != ActionTransactionEvent {
		return trace{step: call.Action, transactionID: "", phase: PhaseNone}
	}

	sent, err := d.event(call.Payload)
	if err != nil {
		return trace{step: StepUpdated, transactionID: "", phase: PhaseNone}
	}

	found := trace{
		step: sent.step, transactionID: sent.transactionID, phase: PhaseNone,
	}

	switch sent.step {
	case StepStarted:
		found.phase = PhaseStarted

		if d.isRefusal(answer) {
			found.phase = PhaseStartRefused
		}
	case StepEnded:
		found.phase = PhaseEnded
	default:
		if d.isRefusal(answer) {
			found.phase = PhaseRefused
		}
	}

	return found
}

// isRefusal reports whether the answer to an event refuses its token. An
// error or an answer that is not valid says nothing about the token.
func (d decoders) isRefusal(answer Message) bool {
	if answer.Kind != KindResult {
		return false
	}

	status, err := d.transaction(answer.Payload)

	return err == nil && status != "" && status != statusAccepted
}
