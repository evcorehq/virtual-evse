// SPDX-License-Identifier: MIT

package fleet

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/evcorehq/virtual-evse/internal/ocpplog"
	"github.com/evcorehq/virtual-evse/station"
)

var (
	errNotStarted = errors.New("no accepted StartTransaction")
	errNotStopped = errors.New("no answer to StopTransaction")
	errRefused    = errors.New("the CSMS refused")
)

// ledger follows the OCPP messages of one station.
type ledger struct {
	records *records
	pairs   *ocpplog.Exchanges

	mu      sync.Mutex
	booted  bool
	started int            // transactions of this session
	open    map[int32]bool // those that are not stopped
	refusal string         // the last refusal of this session
	news    chan struct{}  // closed and replaced at each answer
}

func newLedger(shared *records) *ledger {
	return &ledger{
		records: shared, pairs: ocpplog.NewExchanges(), mu: sync.Mutex{},
		booted: false, started: none, open: map[int32]bool{}, refusal: "",
		news: make(chan struct{}),
	}
}

// follow reads the messages until the channel closes.
func (l *ledger) follow(messages <-chan station.Message) {
	for msg := range messages {
		exchange, isAnswer, err := l.pairs.Next(msg)
		if err != nil || !isAnswer {
			continue // no OCPP-J message, so no answer to count
		}

		l.records.answered(exchange)
		l.enter(exchange)
	}
}

func (l *ledger) enter(exchange ocpplog.Exchange) {
	l.mu.Lock()
	defer l.mu.Unlock()

	switch {
	case exchange.Step == ocpplog.StepStop:
		// EVerest repeats an answer that is an error, so only a valid one
		// closes the transaction.
		if exchange.Passed {
			delete(l.open, exchange.TransactionID)
		}
	case !exchange.Passed:
		l.refusal = exchange.Step + ": " + exchange.Detail
	case exchange.Step == ocpplog.StepBoot:
		l.booted = true
	case exchange.Step == ocpplog.StepStart:
		l.started++
		l.open[exchange.TransactionID] = true
	default:
	}

	close(l.news)
	l.news = make(chan struct{})
}

// begin starts a new session.
func (l *ledger) begin() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.started = none
	l.refusal = ""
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

// awaitStart waits for the first accepted StartTransaction of the session.
func (l *ledger) awaitStart(ctx context.Context) error {
	return l.await(ctx, func() error {
		if l.started == none {
			return errNotStarted
		}

		return nil
	})
}

// settle waits until every transaction of the session is stopped, at most
// limit. least is the number of transactions that the session needs.
func (l *ledger) settle(
	ctx context.Context,
	least int,
	limit time.Duration,
) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	return l.await(ctx, func() error {
		switch {
		case l.started < least && l.refusal != "":
			return fmt.Errorf("%w %s", errRefused, l.refusal)
		case l.started < least:
			return errNotStarted
		case len(l.open) > none:
			return errNotStopped
		default:
			return nil
		}
	})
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
