//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package chance_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/evcorehq/virtual-evse/chance"
)

const (
	seed     = 42
	first    = 1
	none     = 0
	stations = 100
	sessions = 100
	always   = 100

	usage = "write it as"
)

func TestParse(t *testing.T) {
	t.Parallel()

	const (
		half   = 0.5
		reboot = 12
	)

	table, err := chance.Parse(strings.NewReader(
		"# events\n\n0.5%  unplug-early\n 12% reboot # often\n"))
	if err != nil {
		t.Fatal(err)
	}

	if len(table) != len([]float64{half, reboot}) ||
		table[chance.UnplugEarly] != half || table[chance.Reboot] != reboot {
		t.Errorf("table = %v", table)
	}
}

func TestParse_namesTheLine(t *testing.T) {
	t.Parallel()

	const longLine = 100_000

	for text, want := range map[string]string{
		"reboot":                      "line 1: invalid random events: write",
		"5 reboot":                    usage,
		"x% reboot":                   usage,
		"5% reboot now":               usage,
		"0% reboot":                   "not above 0%",
		"NaN% reboot":                 "not above 0%",
		"101% reboot":                 "at most 100%",
		"\n5% dance":                  `line 2: invalid random events: unknown`,
		"5% reboot\n5% reboot":        "twice",
		strings.Repeat("#", longLine): "too long",
	} {
		_, err := chance.Parse(strings.NewReader(text))
		if !errors.Is(err, chance.ErrInvalid) ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("%.20q: got %v, want %q", text, err, want)
		}
	}
}

func every(odds float64) chance.Table {
	table := chance.Table{}

	for _, kind := range chance.Kinds() {
		table[kind] = odds
	}

	return table
}

// count returns how often each event is drawn in all sessions of a fleet.
func count(table chance.Table, seed uint64) map[chance.Kind]int {
	drawn := map[chance.Kind]int{}

	for station := range stations {
		for session := range sessions {
			for _, event := range table.Draw(seed, station+first,
				session+first) {
				drawn[event.Kind]++
			}
		}
	}

	return drawn
}

func TestDraw_followsTheOdds(t *testing.T) {
	t.Parallel()

	const (
		odds = 5
		want = stations * sessions * odds / always
		off  = 75 // more than 3 standard deviations
	)

	for _, kind := range chance.Kinds() {
		got := count(chance.Table{kind: odds}, seed)[kind]
		if got < want-off || got > want+off {
			t.Errorf("%s: %d of 10000 sessions, want about %d", kind, got,
				want)
		}
	}
}

func TestDraw_sameSeedSameEvents(t *testing.T) {
	t.Parallel()

	const (
		odds      = 50
		otherSeed = 43
	)

	table := every(odds)
	same, differ := true, false

	for session := range sessions {
		events := table.Draw(seed, first, session)
		same = same && slices.Equal(events, table.Draw(seed, first, session))
		differ = differ ||
			!slices.Equal(events, table.Draw(otherSeed, first, session))
	}

	if !same || !differ {
		t.Errorf("the same seed gives the same events: %t; another seed "+
			"gives others: %t", same, differ)
	}
}

func TestDraw_oddsOfOneEventLeaveTheOthers(t *testing.T) {
	t.Parallel()

	alone := chance.Table{chance.CarPause: always}
	both := chance.Table{chance.CarPause: always, chance.WrongCard: always}

	pause := alone.Draw(seed, first, first)
	events := both.Draw(seed, first, first)

	if len(pause) != first || len(events) != len(both) ||
		events[none].Kind != chance.WrongCard || events[first] != pause[none] {
		t.Errorf("got %v and %v", pause, events)
	}
}

func TestDraw_stopsAtTheEventThatEnds(t *testing.T) {
	t.Parallel()

	for session := range sessions {
		events := every(always).Draw(seed, first, session)

		for index, event := range events {
			isLast := index == len(events)-first
			if event.Kind.Ends() != isLast ||
				event.At < none || event.At >= first {
				t.Errorf("session %d: %v", session, events)
			}
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add("5% unplug-early\n# comment\n2.5% reboot")
	f.Add("1e1% car-pause")
	f.Add("% %")

	f.Fuzz(func(t *testing.T, text string) {
		table, err := chance.Parse(strings.NewReader(text))
		if err != nil && !errors.Is(err, chance.ErrInvalid) {
			t.Errorf("error without ErrInvalid: %v", err)
		}

		checkOdds(t, table)
	})
}

func checkOdds(t *testing.T, table chance.Table) {
	t.Helper()

	for kind, odds := range table {
		if !(odds > none) || odds > always {
			t.Errorf("%s has %g%%", kind, odds)
		}
	}
}

func TestShare(t *testing.T) {
	t.Parallel()

	const (
		draws, least, most = 1000, 700, 800
		large, small       = 75, 25
	)

	// A share of 0 is never drawn.
	shares := []int{large, none, small}
	counts := make([]int, len(shares))

	for index := range draws {
		counts[chance.Share(seed, first, first+index, shares)]++
	}

	if counts[none] < least || counts[none] > most || counts[first] > none {
		t.Errorf("drawn %v times, want about 750, 0 and 250", counts)
	}
}

func TestPick(t *testing.T) {
	t.Parallel()

	const seed, first, stations, choices, least = 3, 1, 300, 3, 60

	counts := make([]int, choices)

	for index := range stations {
		picked := chance.Pick(seed, first+index, choices)
		if picked != chance.Pick(seed, first+index, choices) {
			t.Fatal("the same seed gives another number")
		}

		counts[picked]++
	}

	for choice, count := range counts {
		if count < least {
			t.Errorf("%d is picked %d times of 300", choice, count)
		}
	}
}
