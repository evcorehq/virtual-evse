// SPDX-License-Identifier: MIT

package chance

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
)

// Kind is a random event.
type Kind string

// The random events.
const (
	// WrongCard shows an unknown card first, and the right one after it.
	WrongCard Kind = "wrong-card"
	// UnplugEarly takes the car away before the end of the script.
	UnplugEarly Kind = "unplug-early"
	// CarPause stops the charge for a while.
	CarPause Kind = "car-pause"
	// NetworkLoss cuts the connection to the CSMS for a while.
	NetworkLoss Kind = "network-loss"
	// CarFault makes the car leak current to earth, and leave.
	CarFault Kind = "car-fault"
	// Reboot cuts the power of the station.
	Reboot Kind = "reboot"
)

// ErrInvalid is the error that every wrong table wraps.
var ErrInvalid = errors.New("invalid random events")

var (
	errForm    = errors.New(`write it as "5% unplug-early"`)
	errPercent = errors.New("not above 0% and at most 100%")
	errKind    = errors.New("unknown event")
	errTwice   = errors.New("the event is there twice")
)

const (
	never      = 0
	always     = 100
	lineFields = 2
	floatBits  = 64
	stationBit = 32
	one        = 1

	// carDraw keeps the draws of [Share] apart from those of the events.
	eventDraw = 0
	carDraw   = 1 << 31

	// An event happens between these parts of the charging time, so that
	// there is a charge to disturb and time left to see the effect.
	earliest = 0.05
	latest   = 0.9
)

// Kinds returns every event, in the order of the draws.
func Kinds() []Kind {
	return []Kind{
		WrongCard, UnplugEarly, CarPause, CarFault, Reboot, NetworkLoss,
	}
}

// Ends reports whether the event ends the charging session.
func (k Kind) Ends() bool {
	return k == UnplugEarly || k == CarFault || k == Reboot
}

// at turns a random number from 0 to 1 into the moment of the event.
func (k Kind) at(moment float64) float64 {
	if k == WrongCard {
		return never
	}

	return earliest + moment*(latest-earliest)
}

// Table holds the chance of each event per charging session, in percent.
type Table map[Kind]float64

// Event is an event of one session.
type Event struct {
	Kind Kind
	// At is when it happens, as a part of the charging time from 0 to 1.
	// It is 0 for [WrongCard], which happens before the charge.
	At float64
}

// Parse reads a table. Its error names the line and wraps [ErrInvalid].
func Parse(r io.Reader) (Table, error) {
	table := Table{}
	scanner := bufio.NewScanner(r)

	for line := one; scanner.Scan(); line++ {
		text, _, _ := strings.Cut(scanner.Text(), "#")

		words := strings.Fields(text)
		if len(words) == never {
			continue
		}

		err := table.add(words)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w: %w", line, ErrInvalid, err)
		}
	}

	err := scanner.Err()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}

	return table, nil
}

// Pick returns a number from 0 to choices-1 for a station: each is as likely
// as the others. station counts from 1. The same seed gives the same number.
func Pick(seed uint64, station, choices int) int {
	// Draw takes the sessions from 1 on, so this one is free.
	return sourceOf(seed, station, never, eventDraw).IntN(choices)
}

// Share returns a number from 0 to len(shares)-1 for one session of one
// station. Each number is as likely as its share of the sum of the shares,
// which must be above 0. station and session count from 1. The same seed gives
// the same number, and the draw leaves the events of [Table.Draw] alone.
func Share(seed uint64, station, session int, shares []int) int {
	sum := never
	for _, share := range shares {
		sum += share
	}

	left := sourceOf(seed, station, session, carDraw).IntN(sum)

	return slices.IndexFunc(shares, func(share int) bool {
		left -= share

		return left < never
	})
}

func sourceOf(
	seed uint64, station, session int, draw uint64,
) *rand.Rand {
	//nolint:gosec // a simulation, and small numbers
	return rand.New(rand.NewPCG(seed,
		uint64(station)<<stationBit|draw|uint64(session)))
}

// Draw returns the events of one session of one station, in the order in
// which they happen. station and session count from 1. An event that ends
// the session is the last one.
func (t Table) Draw(seed uint64, station, session int) []Event {
	source := sourceOf(seed, station, session, eventDraw)

	var events []Event

	for _, kind := range Kinds() {
		// Every event takes its two numbers, so that the odds of one do not
		// change the draws of the next.
		dice, moment := source.Float64()*always, source.Float64()

		if dice < t[kind] {
			events = append(events, Event{Kind: kind, At: kind.at(moment)})
		}
	}

	slices.SortStableFunc(events, func(a, b Event) int {
		return cmp.Compare(a.At, b.At)
	})

	last := slices.IndexFunc(events, func(event Event) bool {
		return event.Kind.Ends()
	})
	if last < never {
		return events
	}

	return events[:last+one]
}

func (t Table) add(words []string) error {
	if len(words) != lineFields {
		return errForm
	}

	percent, kind := words[never], Kind(words[one])

	digits, isPercent := strings.CutSuffix(percent, "%")

	odds, err := strconv.ParseFloat(digits, floatBits)
	if err != nil || !isPercent {
		return errForm
	}

	switch _, twice := t[kind]; {
	case !(odds > never) || odds > always:
		return fmt.Errorf("%w: %s", errPercent, percent)
	case !slices.Contains(Kinds(), kind):
		return fmt.Errorf("%w %q", errKind, kind)
	case twice:
		return fmt.Errorf("%w: %s", errTwice, kind)
	default:
	}

	t[kind] = odds

	return nil
}
