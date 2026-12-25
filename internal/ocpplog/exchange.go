// SPDX-License-Identifier: MIT

package ocpplog

import (
	"fmt"
	"time"

	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	"github.com/evcorehq/ocpp16messages/stoptransaction"
	"github.com/evcorehq/virtual-evse/station"
)

// NoTransaction is the TransactionID of an [Exchange] that names none.
const NoTransaction = 0

const noTime = 0

// Exchange is one request of the station and its answer.
type Exchange struct {
	Result

	// Took is the time from the request to the answer.
	Took time.Duration
	// TransactionID is the transactionId of StartTransaction.conf or
	// StopTransaction.req, and [NoTransaction] for the others.
	TransactionID int32
}

// Exchanges pairs the requests of a station with their answers, message by
// message. Make one with [NewExchanges].
type Exchanges struct {
	waiting map[string]request
}

type request struct {
	call ocpp16j.Call
	sent time.Time
}

// NewExchanges returns an empty pairing.
func NewExchanges() *Exchanges {
	return &Exchanges{waiting: map[string]request{}}
}

// Next takes the next message. It returns true when the message answers a
// request of the station. The [Result] passes as in [Check]; a request that
// is no step of a session passes with any CALLRESULT.
func (e *Exchanges) Next(msg station.Message) (Exchange, bool, error) {
	message, err := ocpp16j.Parse([]byte(msg.Text))
	if err != nil {
		return noExchange(), false, fmt.Errorf("%w: %w", ErrMalformed, err)
	}

	uniqueID := message.UniqueId().Value()
	call, isCall := message.(ocpp16j.Call)

	if msg.Sent {
		if isCall {
			e.waiting[uniqueID] = request{call: call, sent: msg.Time}
		}

		return noExchange(), false, nil
	}

	asked, known := e.waiting[uniqueID]
	if isCall || !known {
		return noExchange(), false, nil
	}

	delete(e.waiting, uniqueID)

	return Exchange{
		Result:        judgeAny(string(asked.call.Action()), message),
		Took:          msg.Time.Sub(asked.sent),
		TransactionID: transactionOf(asked.call, message),
	}, true, nil
}

func noExchange() Exchange {
	return Exchange{
		Result:        Result{Step: "", Passed: false, Detail: ""},
		Took:          noTime,
		TransactionID: NoTransaction,
	}
}

// judgeAny judges the answer to any request.
func judgeAny(action string, answer ocpp16j.Message) Result {
	switch action {
	case StepBoot, StepAuthorize, StepStart, StepMeter, StepStop:
		return judge(action, answer)
	default:
	}

	callError, isError := answer.(ocpp16j.CallError)
	if isError {
		return Result{
			Step: action, Passed: false,
			Detail: "sent, CALLERROR " + callError.ErrorCode().String(),
		}
	}

	return Result{Step: action, Passed: true, Detail: "answered"}
}

// transactionOf returns the transactionId of the exchange. A payload that
// is not valid has none; judge reports it.
func transactionOf(call ocpp16j.Call, answer ocpp16j.Message) int32 {
	result, isResult := answer.(ocpp16j.CallResult)

	switch string(call.Action()) {
	case StepStart:
		if !isResult {
			return NoTransaction
		}

		conf, err := ocpp16j.DecodePayload[starttransaction.Conf](
			result.Payload())
		if err != nil {
			return NoTransaction
		}

		return conf.TransactionId().Value()
	case StepStop:
		req, err := ocpp16j.DecodePayload[stoptransaction.Req](call.Payload())
		if err != nil {
			return NoTransaction
		}

		return req.TransactionId().Value()
	default:
		return NoTransaction
	}
}
