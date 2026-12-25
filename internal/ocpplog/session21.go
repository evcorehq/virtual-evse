// SPDX-License-Identifier: MIT

package ocpplog

import (
	"fmt"

	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/authorize"
	"github.com/evcorehq/ocpp21messages/bootnotification"
	"github.com/evcorehq/ocpp21messages/transactionevent"
	types "github.com/evcorehq/ocpp21types"
)

// The steps of an OCPP 2.1 session that OCPP 1.6 does not have. Each is a
// TransactionEventRequest (OCPP 2.1 Part 2, use cases E02 and E06). The step
// MeterValues is one that carries a meter value (use case J02).
const (
	StepStarted = "TransactionStarted"
	StepEnded   = "TransactionEnded"
)

const actionTransactionEvent = "TransactionEvent"

func session21() session {
	return session{
		parse:  parse21,
		isStep: isStep21,
		status: status21,
		steps: []string{
			StepBoot, StepAuthorize, StepStarted, StepMeter, StepEnded,
		},
	}
}

func parse21(text []byte) (Message, error) {
	message, err := ocpp21j.Parse(text)
	if err != nil {
		return Message{}, fmt.Errorf("read OCPP 2.1: %w", err)
	}

	read := Message{
		ID: message.MessageId().Value(), Action: "", ErrorCode: "",
		Payload: nil, Kind: KindOther,
	}

	switch message := message.(type) {
	case ocpp21j.Call:
		read.Kind = KindCall
		read.Action = message.Action().String()
		read.Payload = message.Payload()
	case ocpp21j.CallResult:
		read.Kind = KindResult
		read.Payload = message.Payload()
	case ocpp21j.CallError:
		read.Kind = KindError
		read.ErrorCode = message.ErrorCode().String()
	default:
	}

	return read, nil
}

func isStep21(step string, call Message) bool {
	if step == StepBoot || step == StepAuthorize {
		return call.Action == step
	}

	if call.Action != actionTransactionEvent {
		return false
	}

	event, err := ocpp21j.DecodeRequest[transactionevent.Request](
		call.Payload)
	if err != nil {
		return false
	}

	switch step {
	case StepStarted:
		return event.EventType() == types.TransactionEventEnumTypeStarted
	case StepMeter:
		return len(event.MeterValue()) > none
	case StepEnded:
		return event.EventType() == types.TransactionEventEnumTypeEnded
	default:
		return false
	}
}

const none = 0

// status21 returns RegistrationStatusEnumType for BootNotification, and
// AuthorizationStatusEnumType of idTokenInfo for the others. The CSMS leaves
// idTokenInfo out of the response to an event without an idToken.
func status21(step string, payload []byte) (string, error) {
	read := eventStatus21

	switch step {
	case StepBoot:
		read = bootStatus21
	case StepAuthorize:
		read = authorizeStatus21
	default:
	}

	status, err := read(payload)
	if err != nil {
		return "", fmt.Errorf("%s: %w", step, err)
	}

	return status, nil
}

func bootStatus21(payload []byte) (string, error) {
	boot, err := ocpp21j.DecodeResponse[bootnotification.Response](payload)
	if err != nil {
		return "", err
	}

	return boot.Status().String(), nil
}

func authorizeStatus21(payload []byte) (string, error) {
	answer, err := ocpp21j.DecodeResponse[authorize.Response](payload)
	if err != nil {
		return "", err
	}

	return answer.IdTokenInfo().Status().String(), nil
}

func eventStatus21(payload []byte) (string, error) {
	event, err := ocpp21j.DecodeResponse[transactionevent.Response](payload)
	if err != nil {
		return "", err
	}

	info := event.IdTokenInfo()
	if info == nil {
		return "", nil
	}

	return info.Status().String(), nil
}
