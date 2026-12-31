//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/vevseapi"
)

// withActions returns a model that shows the list of actions of cp001.
func withActions(t *testing.T) *Model {
	t.Helper()

	model := withFleet(t, 2)
	model.cfg.Named = []NamedCard{{Name: "expired", Card: "0A1B MacAddress"}}

	press(model, "A")

	return model
}

func TestDeeds(t *testing.T) {
	t.Parallel()

	names := map[string]bool{}

	for _, one := range withActions(t).deeds() {
		if names[one.name] {
			t.Errorf("two actions have the name %q", one.name)
		}

		names[one.name] = true

		wantDeed(t, one)
	}
}

func wantDeed(t *testing.T, one deed) {
	t.Helper()

	if one.isTitle() {
		return
	}

	if one.about == "" {
		t.Errorf("%s does not say what happens", one.name)
	}

	_, err := script.Parse(strings.NewReader(strings.Join(one.lines, "\n")))
	if one.run == nil && err != nil {
		t.Errorf("%s: %v", one.name, err)
	}
}

func TestActionList(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string
		keys []string
		want string
	}{
		{"opens", nil, "Start: plug in, show the card"},
		{"explains", nil, "script: plug-in, token"},
		{"does", []string{enter}, "Start: plug in, show the card on cp001…"},
		{"second", []string{"j", "j", enter}, "Stop, the cable stays in on cp"},
		{
			"over a title",
			[]string{"j", "j", "j", "j", "j", "j"},
			"without a card",
		},
		{
			"back over a title",
			[]string{"j", "j", "j", "j", "j", "j", "k"},
			"in the middle",
		},
		{"first line is a title", []string{"k"}, "script: plug-in, token"},
		{"picks", []string{keySpace, "j", keySpace}, "enter does 2"},
		{
			"picked run",
			[]string{"j", keySpace, "k", keySpace, enter},
			"Start: show the card, plug in, Start: plug in",
		},
		{"unpicks", []string{keySpace, keySpace}, "enter does it"},
		{"last", []string{"G"}, "script: fault permanent"},
		{"other keys work", []string{"u"}, unplugs},
		{"closes", []string{escape}, "[2] Stations"},
		{"messages and back", []string{"l", "h"}, "enter does it"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			model := withActions(t)
			press(model, test.keys...)
			wantTexts(t, model, test.want)
		})
	}
}

func TestActionList_marks(t *testing.T) {
	t.Parallel()

	model := withActions(t)
	model.Update(tea.WindowSizeMsg{Width: width, Height: 70})
	model.Update(fleetMsg{fleet: testFleet(2), now: conditions{
		stationID: cp1,
		faults: []*vevseapi.ActiveFault{
			{Evse: firstEVSE, Fault: "tilt"},
			{Evse: firstEVSE + 1, Fault: "water"},
		},
		network: &vevseapi.GetNetworkResponse{Silent: true},
	}})
	wantTexts(t, model, "● Silent", "○ Good", "● tilt", "○ water")

	press(model, "G")

	for !strings.HasPrefix(model.chosen().name, "tilt") {
		press(model, "k")
	}

	press(model, enter)
	wantTexts(t, model, "script: clear-fault tilt")
}

func TestActionList_click(t *testing.T) {
	t.Parallel()

	model := withActions(t)
	click(t, model, "Unplug")
	wantTexts(t, model, "Unplug on cp001…")

	before := model.notice
	click(t, model, "Session")

	// The last line under the list, which has more actions than fit.
	click(t, model, "script: ")

	if model.notice != before {
		t.Errorf("a line without an action does %+v", model.notice)
	}
}

func withSingles(t *testing.T, stationIDs ...string) *Model {
	t.Helper()

	model := newTestModel(t)
	model.Update(fleetMsg{stations: singles(stationIDs...)})
	press(model, "A")

	return model
}

func singles(stationIDs ...string) []*vevseapi.StationInfo {
	list := make([]*vevseapi.StationInfo, len(stationIDs))
	for index, stationID := range stationIDs {
		list[index] = &vevseapi.StationInfo{
			StationId: stationID, State: "running", Evses: 1,
		}
	}

	return list
}

// A picked card is still picked when another one takes its place.
func TestActionList_cardChanges(t *testing.T) {
	t.Parallel()

	model := withSingles(t, cp1)
	model.token.Token = "AAAA"

	for model.chosen().key != "Show the card" {
		press(model, "j")
	}

	press(model, keySpace)

	model.token.Token = "BBBB"

	press(model, enter)
	wantTexts(t, model, "Show the card BBBB on cp001…")
}

// An action that waits for its card does not go to another station.
func TestActionList_stationIsGone(t *testing.T) {
	t.Parallel()

	model := withSingles(t, cp1, cp2)
	press(model, enter)
	model.Update(fleetMsg{stations: singles(cp2)})
	press(model, "A", "B", enter)
	wantTexts(t, model, "not there any more: cp001")
}
