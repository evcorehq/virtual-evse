// SPDX-License-Identifier: MIT

package ocpplog

import (
	"fmt"

	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/authorize"
	"github.com/evcorehq/ocpp201messages/bootnotification"
	"github.com/evcorehq/ocpp201messages/transactionevent"
	types "github.com/evcorehq/ocpp201types"
)

func session201() session {
	return session2(parse201, decoders{
		event: event201, boot: bootStatus201,
		authorize: authorizeStatus201, transaction: eventStatus201,
	})
}

func parse201(text []byte) (Message, error) {
	message, err := ocpp201j.Parse(text)
	if err != nil {
		return Message{}, fmt.Errorf("read OCPP 2.0.1: %w", err)
	}

	read := Message{
		ID: message.MessageId().Value(), Action: "", ErrorCode: "",
		ErrorText: "", Payload: nil, Kind: KindOther,
	}

	switch message := message.(type) {
	case ocpp201j.Call:
		read.Kind = KindCall
		read.Action = message.Action().String()
		read.Payload = message.Payload()
	case ocpp201j.CallResult:
		read.Kind = KindResult
		read.Payload = message.Payload()
	case ocpp201j.CallError:
		read.Kind = KindError
		read.ErrorCode = message.ErrorCode().String()
		read.ErrorText = message.ErrorDescription()
	default:
	}

	return read, nil
}

func event201(payload []byte) (event, error) {
	sent, err := ocpp201j.DecodeRequest[transactionevent.Request](payload)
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
		step = stepUpdated
	}

	return event{
		step:          step,
		transactionID: sent.TransactionInfo().TransactionId().Value(),
		hasMeterValue: len(sent.MeterValue()) > none,
	}, nil
}

func bootStatus201(payload []byte) (string, error) {
	boot, err := ocpp201j.DecodeResponse[bootnotification.Response](payload)
	if err != nil {
		return "", err
	}

	return boot.Status().String(), nil
}

func authorizeStatus201(payload []byte) (string, error) {
	answer, err := ocpp201j.DecodeResponse[authorize.Response](payload)
	if err != nil {
		return "", err
	}

	return answer.IdTokenInfo().Status().String(), nil
}

func eventStatus201(payload []byte) (string, error) {
	event, err := ocpp201j.DecodeResponse[transactionevent.Response](payload)
	if err != nil {
		return "", err
	}

	info := event.IdTokenInfo()
	if info == nil {
		return "", nil
	}

	return info.Status().String(), nil
}
