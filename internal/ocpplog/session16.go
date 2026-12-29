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
)

// The steps of an OCPP 1.6 session, in order. Each is the Action of a
// request the station sends (OCPP 1.6, chapter 6). Boot, authorize and meter
// values are steps of an OCPP 2.0.1 or 2.1 session too.
const (
	StepBoot      = string(ocpp16j.ActionBootNotification)
	StepAuthorize = string(ocpp16j.ActionAuthorize)
	StepStart     = string(ocpp16j.ActionStartTransaction)
	StepMeter     = string(ocpp16j.ActionMeterValues)
	StepStop      = string(ocpp16j.ActionStopTransaction)
)

func session16() session {
	return session{
		parse: parse16,
		isStep: func(step string, call Message) bool {
			return call.Action == step
		},
		status: status16,
		trace:  trace16,
		steps: []string{
			StepBoot, StepAuthorize, StepStart, StepMeter, StepStop,
		},
	}
}

func parse16(text []byte) (Message, error) {
	message, err := ocpp16j.Parse(text)
	if err != nil {
		return Message{}, fmt.Errorf("read OCPP 1.6: %w", err)
	}

	read := Message{
		ID: message.UniqueId().Value(), Action: "", ErrorCode: "",
		ErrorText: "", Payload: nil, Kind: KindOther,
	}

	switch message := message.(type) {
	case ocpp16j.Call:
		read.Kind = KindCall
		read.Action = string(message.Action())
		read.Payload = message.Payload()
	case ocpp16j.CallResult:
		read.Kind = KindResult
		read.Payload = message.Payload()
	case ocpp16j.CallError:
		read.Kind = KindError
		read.ErrorCode = message.ErrorCode().String()
		read.ErrorText = message.ErrorDescription()
	default:
	}

	return read, nil
}

// status16 returns RegistrationStatus for BootNotification, and
// AuthorizationStatus of idTagInfo for Authorize and StartTransaction.
func status16(step string, payload []byte) (string, error) {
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

// trace16 finds the transactionId in StartTransaction.conf, where the CSMS
// chooses it, or in StopTransaction.req. A payload that is not valid has none.
func trace16(call, answer Message) trace {
	found := trace{step: call.Action, transactionID: "", phase: PhaseNone}

	switch call.Action {
	case StepStart:
		found.phase = PhaseStarted

		if answer.Kind != KindResult {
			return found
		}

		found.transactionID, found.phase = started16(answer.Payload)
	case StepStop:
		found.phase = PhaseEnded

		req, err := ocpp16j.DecodePayload[stoptransaction.Req](call.Payload)
		if err == nil {
			found.transactionID = req.TransactionId().String()
		}
	default:
	}

	return found
}

// started16 reads the answer to StartTransaction.
func started16(payload []byte) (string, Phase) {
	conf, err := ocpp16j.DecodePayload[starttransaction.Conf](payload)
	if err != nil {
		return "", PhaseStarted
	}

	phase := PhaseStarted
	if conf.IdTagInfo().Status().String() != statusAccepted {
		phase = PhaseStartRefused
	}

	return conf.TransactionId().String(), phase
}
