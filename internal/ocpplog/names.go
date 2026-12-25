// SPDX-License-Identifier: MIT

package ocpplog

import (
	"fmt"

	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/virtual-evse/station"
)

// Named is a message in the words of a person who reads it.
type Named struct {
	// Action is the action of the request, also for its answer. It is
	// empty for an answer to an unknown request.
	Action string
	// Content is the payload, or the code and the description of a
	// CALLERROR.
	Content string
}

// Names finds the action of every message of a station: an answer does not
// carry it. Make one with [NewNames].
type Names struct {
	asked map[asked]string
}

// asked identifies a request. Both sides choose their own IDs, so the same
// one can name two requests, one in each direction.
type asked struct {
	isSent   bool
	uniqueID string
}

// NewNames returns a Names that has seen no message.
func NewNames() *Names {
	return &Names{asked: map[asked]string{}}
}

// Next takes the next message.
func (n *Names) Next(msg station.Message) (Named, error) {
	message, err := ocpp16j.Parse([]byte(msg.Text))
	if err != nil {
		return Named{Action: "", Content: msg.Text},
			fmt.Errorf("%w: %w", ErrMalformed, err)
	}

	uniqueID := message.UniqueId().Value()

	call, isCall := message.(ocpp16j.Call)
	if isCall {
		action := string(call.Action())
		n.asked[asked{isSent: msg.Sent, uniqueID: uniqueID}] = action

		return Named{Action: action, Content: string(call.Payload())}, nil
	}

	request := asked{isSent: !msg.Sent, uniqueID: uniqueID}
	action := n.asked[request]
	delete(n.asked, request)

	return Named{Action: action, Content: answerContent(message)}, nil
}

func answerContent(answer ocpp16j.Message) string {
	switch answer := answer.(type) {
	case ocpp16j.CallResult:
		return string(answer.Payload())
	case ocpp16j.CallError:
		return "CALLERROR " + answer.ErrorCode().String() + " " +
			answer.ErrorDescription()
	default:
		return ""
	}
}
