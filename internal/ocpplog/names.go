// SPDX-License-Identifier: MIT

package ocpplog

import (
	"fmt"

	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/station"
)

// Named is a message in the words of a person who reads it.
type Named struct {
	// Action is the action of the request, also for its answer. It is
	// empty for an answer to an unknown request.
	Action string
	// Content is the payload, or the code and the description of an error.
	Content string
	// IsAnswer is true for a CALLRESULT and a CALLERROR.
	IsAnswer bool
}

// Names finds the action of every message of a station: an answer does not
// carry it. Make one with [NewNames].
type Names struct {
	rules   session
	problem error
	asked   map[asked]string
}

// asked identifies a request. Both sides choose their own IDs, so the same
// one can name two requests, one in each direction.
type asked struct {
	isSent   bool
	uniqueID string
}

// NewNames returns a Names that has seen no message of a station that speaks
// version. With an unknown version, each call of Next returns [ErrVersion].
func NewNames(version profile.Version) *Names {
	rules, err := sessionOf(version)

	return &Names{rules: rules, problem: err, asked: map[asked]string{}}
}

// Next takes the next message. With an error, Content is the text of the
// message.
func (n *Names) Next(msg station.Message) (Named, error) {
	if n.problem != nil {
		return Named{Action: "", Content: msg.Text, IsAnswer: false}, n.problem
	}

	message, err := n.rules.parse([]byte(msg.Text))
	if err != nil {
		return Named{Action: "", Content: msg.Text, IsAnswer: false},
			fmt.Errorf("%w: %w", ErrMalformed, err)
	}

	named := Named{
		Action: message.Action, Content: string(message.Payload),
		IsAnswer: message.Kind == KindResult || message.Kind == KindError,
	}

	switch message.Kind {
	case KindCall:
		n.asked[asked{isSent: msg.Sent, uniqueID: message.ID}] = named.Action
	case KindResult:
		named.Action = n.answered(msg, message)
	case KindError:
		named.Action = n.answered(msg, message)
		named.Content = "CALLERROR " + message.ErrorCode + " " +
			message.ErrorText
	case KindResultError:
		// The request is no longer known: its answer came before.
		named.Content = "CALLRESULTERROR " + message.ErrorCode + " " +
			message.ErrorText
	case KindOther:
		fallthrough
	default: // a SEND, which has no answer
	}

	return named, nil
}

// answered returns the action of the request that a message answers, and
// forgets it.
func (n *Names) answered(msg station.Message, answer Message) string {
	request := asked{isSent: !msg.Sent, uniqueID: answer.ID}
	action := n.asked[request]
	delete(n.asked, request)

	return action
}
