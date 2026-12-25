// SPDX-License-Identifier: MIT

package ocpplog

import (
	"fmt"
	"slices"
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

// Exchanges pairs the requests of an OCPP 1.6 station with their answers,
// message by message. Make one with [NewExchanges].
type Exchanges struct {
	waiting map[string]request
}

type request struct {
	sent time.Time
	call Message
}

// NewExchanges returns an empty pairing.
func NewExchanges() *Exchanges {
	return &Exchanges{waiting: map[string]request{}}
}

// Next takes the next message. It returns true when the message answers a
// request of the station. The [Result] passes as in [Check]; a request that
// is no step of a session passes with any CALLRESULT.
func (e *Exchanges) Next(msg station.Message) (Exchange, bool, error) {
	message, err := parse16([]byte(msg.Text))
	if err != nil {
		return noExchange(), false, fmt.Errorf("%w: %w", ErrMalformed, err)
	}

	isCall := message.Kind == KindCall

	if msg.Sent {
		if isCall {
			e.waiting[message.ID] = request{call: message, sent: msg.Time}
		}

		return noExchange(), false, nil
	}

	asked, known := e.waiting[message.ID]
	if isCall || !known {
		return noExchange(), false, nil
	}

	delete(e.waiting, message.ID)

	return Exchange{
		Result:        judgeAny(asked.call.Action, message),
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
func judgeAny(action string, answer Message) Result {
	rules := session16()

	// The checks of a step do not fit the answers to other requests.
	if slices.Contains(rules.steps, action) || answer.Kind == KindError {
		return rules.judgeAnswer(action, answer)
	}

	return Result{Step: action, Passed: true, Detail: "answered"}
}

// transactionOf returns the transactionId of the exchange. A payload that
// is not valid has none; judgeAny reports it.
func transactionOf(call, answer Message) int32 {
	switch call.Action {
	case StepStart:
		if answer.Kind != KindResult {
			return NoTransaction
		}

		conf, err := ocpp16j.DecodePayload[starttransaction.Conf](
			answer.Payload)
		if err != nil {
			return NoTransaction
		}

		return conf.TransactionId().Value()
	case StepStop:
		req, err := ocpp16j.DecodePayload[stoptransaction.Req](call.Payload)
		if err != nil {
			return NoTransaction
		}

		return req.TransactionId().Value()
	default:
		return NoTransaction
	}
}
