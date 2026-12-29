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

func session21() session {
	return session2(parse21, decoders{
		event: event21, boot: bootStatus21,
		authorize: authorizeStatus21, transaction: eventStatus21,
	})
}

func parse21(text []byte) (Message, error) {
	message, err := ocpp21j.Parse(text)
	if err != nil {
		return Message{}, fmt.Errorf("read OCPP 2.1: %w", err)
	}

	read := Message{
		ID: message.MessageId().Value(), Action: "", ErrorCode: "",
		ErrorText: "", Payload: nil, Kind: KindOther,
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
		read.ErrorText = message.ErrorDescription()
	case ocpp21j.Send:
		read.Action = message.Action().String()
		read.Payload = message.Payload()
	case ocpp21j.CallResultError:
		read.Kind = KindResultError
		read.ErrorCode = message.ErrorCode().String()
		read.ErrorText = message.ErrorDescription()
	default:
	}

	return read, nil
}

func event21(payload []byte) (event, error) {
	sent, err := ocpp21j.DecodeRequest[transactionevent.Request](payload)
	if err != nil {
		return event{}, err
	}

	var step string

	switch sent.EventType() {
	case types.TransactionEventEnumTypeStarted:
		step = StepStarted
	case types.TransactionEventEnumTypeEnded:
		step = StepEnded
	case types.TransactionEventEnumTypeUpdated:
		fallthrough
	default:
		step = StepUpdated
	}

	return event{
		step:          step,
		transactionID: sent.TransactionInfo().TransactionId().Value(),
		hasMeterValue: len(sent.MeterValue()) > none,
	}, nil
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
