// SPDX-License-Identifier: MIT

package fleet

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/evcorehq/virtual-evse/internal/ocpplog"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/station"
)

var (
	errNotStarted = errors.New("no accepted start of a transaction")
	errNotStopped = errors.New("no answer to the end of the transaction")
	errRefused    = errors.New("the CSMS refused")
)

// ledger follows the OCPP messages of one station.
type ledger struct {
	records *records
	version profile.Version
	pairs   *ocpplog.Exchanges
	names   *ocpplog.Names

	mu      sync.Mutex
	booted  bool
	started int             // transactions of this session
	open    map[string]bool // those that are not stopped
	refusal string          // the last refusal of this session
	isCut   bool            // a refusal ended a transaction
	// answers has the last answer to each action, of either side.
	answers map[string]string
	news    chan struct{} // closed and replaced at each answer
}

func newLedger(shared *records, version profile.Version) *ledger {
	return &ledger{
		records: shared, version: version,
		pairs: ocpplog.NewExchanges(version), mu: sync.Mutex{},
		booted: false, started: none, open: map[string]bool{}, refusal: "",
		isCut: false, answers: map[string]string{},
		names: ocpplog.NewNames(version),
		news:  make(chan struct{}),
	}
}

// follow reads the messages until the channel closes.
func (l *ledger) follow(messages <-chan station.Message) {
	for msg := range messages {
		l.keepAnswer(msg)

		exchange, isAnswer, err := l.pairs.Next(msg)
		if err != nil || !isAnswer {
			continue // no OCPP-J message, so no answer to count
		}

		l.records.answered(l.version, exchange)
		l.enter(exchange)
	}
}

// keepAnswer remembers the content of an answer, of the station or the CSMS.
func (l *ledger) keepAnswer(msg station.Message) {
	named, err := l.names.Next(msg)
	if err != nil || !named.IsAnswer || named.Action == "" {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.answers[named.Action] = named.Content
	l.tell()
}

// forget drops the answers to the actions, to wait for new ones.
func (l *ledger) forget(actions ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	for _, action := range actions {
		delete(l.answers, action)
	}
}

// awaitAnswer waits for an answer to the action and returns its content.
func (l *ledger) awaitAnswer(
	ctx context.Context, action string,
) (string, error) {
	var content string

	err := l.await(ctx, func() error {
		found, ok := l.answers[action]
		if !ok {
			return fmt.Errorf("%s: %w", action, errNoAnswer)
		}

		content = found

		return nil
	})

	return content, err
}

// tell wakes those who wait. The caller holds mu.
func (l *ledger) tell() {
	close(l.news)
	l.news = make(chan struct{})
}

func (l *ledger) enter(exchange ocpplog.Exchange) {
	l.mu.Lock()
	defer l.mu.Unlock()

	switch {
	case exchange.Phase == ocpplog.PhaseEnded:
		// EVerest repeats an answer that is an error, so only a valid one
		// closes the transaction.
		if exchange.Passed {
			delete(l.open, exchange.TransactionID)
		}
	case !exchange.Passed:
		l.refusal = exchange.Action + ": " + exchange.Detail

		// The station ends a refused transaction itself (OCPP 2.x, use case
		// E05).
		if exchange.Phase == ocpplog.PhaseStartRefused ||
			exchange.Phase == ocpplog.PhaseRefused &&
				l.open[exchange.TransactionID] {
			l.isCut = true
			delete(l.open, exchange.TransactionID)
		}
	case exchange.Action == ocpplog.StepBoot:
		l.booted = true
	case exchange.Phase == ocpplog.PhaseStarted:
		l.started++
		l.open[exchange.TransactionID] = true
	default:
	}

	l.tell()
}

// begin starts a new session.
func (l *ledger) begin() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.started = none
	l.refusal = ""
	l.isCut = false
	clear(l.open)
}

// awaitBoot waits for the accepted BootNotification.
func (l *ledger) awaitBoot(ctx context.Context) error {
	return l.await(ctx, func() error {
		if l.booted {
			return nil
		}

		return errNotBooted
	})
}

// awaitStart waits for the first accepted transaction of the session.
func (l *ledger) awaitStart(ctx context.Context) error {
	return l.await(ctx, func() error {
		if l.started == none {
			return errNotStarted
		}

		return nil
	})
}

// settle waits until every transaction of the session is stopped, at most
// limit. least is the number of transactions that the session needs. A
// session whose last open transaction was refused cannot recover, so settle
// does not wait for it.
func (l *ledger) settle(
	ctx context.Context,
	least int,
	limit time.Duration,
) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	var cut error

	err := l.await(ctx, func() error {
		switch {
		case l.isCut && len(l.open) == none:
			cut = fmt.Errorf("%w %s", errRefused, l.refusal)

			return nil
		case l.isCut, l.started < least && l.refusal != "":
			return fmt.Errorf("%w %s", errRefused, l.refusal)
		case l.started < least:
			return errNotStarted
		case len(l.open) > none:
			return errNotStopped
		default:
			return nil
		}
	})

	if cut != nil {
		return cut
	}

	return err
}

// await waits until check returns nil. It returns the last error of check
// when ctx ends.
func (l *ledger) await(ctx context.Context, check func() error) error {
	for {
		l.mu.Lock()
		err := check()
		news := l.news
		l.mu.Unlock()

		if err == nil {
			return nil
		}

		select {
		case <-ctx.Done():
			return err
		case <-news:
		}
	}
}
