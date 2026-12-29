// SPDX-License-Identifier: MIT

package ocpplog

import (
	"fmt"
	"slices"
	"time"

	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/station"
)

const noTime = 0

// Exchange is one request of the station and its answer.
type Exchange struct {
	Result

	// Action is the OCPP action of the request.
	Action string
	// Took is the time from the request to the answer.
	Took time.Duration
	// TransactionID is the transaction that Phase is about. It is empty when
	// the messages name none.
	TransactionID string
	// Phase says what the exchange means for the transaction.
	Phase Phase
}

// Exchanges pairs the requests of a station with their answers, message by
// message. Make one with [NewExchanges].
type Exchanges struct {
	rules   session
	problem error
	waiting map[string]request
}

type request struct {
	sent time.Time
	call Message
}

// NewExchanges returns an empty pairing for a station that speaks version.
// With an unknown version, each call of Next returns [ErrVersion].
func NewExchanges(version profile.Version) *Exchanges {
	rules, err := sessionOf(version)

	return &Exchanges{
		rules: rules, problem: err, waiting: map[string]request{},
	}
}

// Next takes the next message. It returns true when the message answers a
// request of the station. The [Result] passes as in [Check]; a request that
// is no step of a session passes with any CALLRESULT.
func (e *Exchanges) Next(msg station.Message) (Exchange, bool, error) {
	if e.problem != nil {
		return noExchange(), false, e.problem
	}

	message, err := e.rules.parse([]byte(msg.Text))
	if err != nil {
		return noExchange(), false, fmt.Errorf("%w: %w", ErrMalformed, err)
	}

	if msg.Sent {
		e.keep(message, msg.Time)

		return noExchange(), false, nil
	}

	asked, known := e.waiting[message.ID]
	isAnswer := message.Kind == KindResult || message.Kind == KindError

	if !isAnswer || !known {
		return noExchange(), false, nil
	}

	delete(e.waiting, message.ID)

	found := e.rules.trace(asked.call, message)

	return Exchange{
		Result:        e.rules.judgeAny(found.step, message),
		Action:        asked.call.Action,
		Took:          msg.Time.Sub(asked.sent),
		TransactionID: found.transactionID,
		Phase:         found.phase,
	}, true, nil
}

// keep remembers a request of the station until its answer comes.
func (e *Exchanges) keep(message Message, sent time.Time) {
	if message.Kind == KindCall {
		e.waiting[message.ID] = request{call: message, sent: sent}
	}
}

func noExchange() Exchange {
	return Exchange{
		Result: Result{Step: "", Passed: false, Detail: ""},
		Action: "", Took: noTime, TransactionID: "", Phase: PhaseNone,
	}
}

// judgeAny judges the answer to any request.
func (s session) judgeAny(step string, answer Message) Result {
	// The checks of a step do not fit the answers to other requests.
	hasCheck := step == StepUpdated || slices.Contains(s.steps, step)
	if hasCheck || answer.Kind == KindError {
		return s.judgeAnswer(step, answer)
	}

	return Result{Step: step, Passed: true, Detail: answeredDetail}
}
