//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package tui

import (
	"errors"
	"fmt"
	"image/color"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/evcorehq/virtual-evse/internal/ocpplog"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	width  = 120
	height = 40
	// cursor stands before the selected station.
	cursor = "▸   ▶ charging  "
	marked = "✓ ▶"

	cp1      = "cp001"
	last     = "cp100"
	keyTab   = "tab"
	cp2      = "cp002"
	down     = "down"
	keyUp    = "up"
	keySpace = "space"
	pause    = "pause"
)

// styling matches the sequences that set colors.
var styling = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

const unplugs = "unplug on cp001…"

var errPlan = errors.New("no such file")

// newTestModel returns a model without a server. The tests do not run the
// commands that would call it.
func newTestModel(t *testing.T) *Model {
	t.Helper()

	model := NewModel(t.Context(), Config{
		Fleets: nil, Stations: nil, Server: "localhost:50051",
		Fleet: Form[*vevseapi.StartFleetRequest]{
			Fields: []Field{
				{Label: "count", Hint: "number of stations", Value: "6"},
				{Label: "script", Hint: "script to run", Value: ""},
			},
			Read: func(values []string) (*vevseapi.StartFleetRequest, error) {
				if values[1] == "" {
					return nil, errPlan
				}

				return &vevseapi.StartFleetRequest{Script: values[1]}, nil
			},
		},
		Status:  func(*vevseapi.Fleet) string { return "the status" },
		Summary: func(*vevseapi.Fleet) string { return "the summary" },
	})
	model.Update(tea.WindowSizeMsg{Width: width, Height: height})

	return model
}

// withFleet returns a model that shows a fleet of count stations.
func withFleet(t *testing.T, count int) *Model {
	t.Helper()

	model := newTestModel(t)
	model.Update(fleetMsg{fleet: testFleet(count), err: nil})

	return model
}

func testFleet(count int) *vevseapi.Fleet {
	stations := make([]*vevseapi.FleetStation, count)
	for index := range stations {
		stations[index] = &vevseapi.FleetStation{
			StationId: fmt.Sprintf("cp%03d", index+1),
			Card:      fmt.Sprintf("EC%06X", index+1),
			State:     "charging", Step: "wait 5m0s", Session: 2,
			Completed: 1, OcppVersion: "2.0.1",
		}
	}

	return &vevseapi.Fleet{
		Speed: 5, Sessions: 3, Seed: 42, Stations: stations,
		Machine: busyMachine(),
		Answers: []*vevseapi.FleetAnswers{{
			Action: "Authorize", Count: 9, Refused: 1, OcppVersion: "2.0.1",
			Average: durationpb.New(90 * time.Millisecond),
			Longest: durationpb.New(250 * time.Millisecond),
		}},
		Log: []*vevseapi.FleetEntry{
			{
				Time: timestamppb.Now(), StationId: cp1,
				Text: "event: reboot",
			},
			{
				Time: timestamppb.Now(), StationId: cp2,
				Text: "event: wrong-card",
			},
		},
	}
}

func busyMachine() *vevseapi.Machine {
	return &vevseapi.Machine{
		Cpus: 4, CpuPercent: 78, MemoryBytes: 16 << 30, FreeBytes: 3 << 30,
	}
}

func TestView_machine(t *testing.T) {
	t.Parallel()

	model := newTestModel(t)
	model.Update(fleetMsg{
		fleet: nil, err: status.Error(codes.NotFound, "no fleet"),
		machine: &vevseapi.GetMachineResponse{
			Machine: busyMachine(), SafeStations: 17,
		},
	})
	wantTexts(t, model, "This machine can take 17 stations now.",
		"4 CPUs, CPU 78%, 3.0 GB free")

	busy := testFleet(3)
	busy.Machine.Busy = true
	busy.Stations[2].State = "stopped"
	busy.Stations[2].Error = "the machine is busy"
	model.Update(fleetMsg{fleet: busy})
	wantTexts(t, model, "Machine   CPU 78%, 3.0 GB free", "■ 1 stopped")
}

func wantTexts(t *testing.T, model *Model, texts ...string) {
	t.Helper()

	shown := screen(t, model)
	for _, text := range texts {
		if !strings.Contains(shown, text) {
			t.Errorf("screen does not show %q:\n%s", text, shown)
		}
	}
}

// screen returns the text of the model without colors. It fails when a line
// or the screen does not have the size of the terminal.
func screen(t *testing.T, model *Model) string {
	t.Helper()

	content := model.View().Content
	lines := strings.Split(content, "\n")

	if len(lines) != model.height {
		t.Errorf("screen has %d lines, want %d", len(lines), model.height)
	}

	for index, line := range lines {
		if got := lipgloss.Width(line); got != model.width {
			t.Errorf("line %d is %d cells wide, want %d", index, got,
				model.width)
		}
	}

	return styling.ReplaceAllString(content, "")
}

func wantNone(t *testing.T, model *Model, text string) {
	t.Helper()

	shown := screen(t, model)
	if strings.Contains(shown, text) {
		t.Errorf("screen shows %q:\n%s", text, shown)
	}
}

// press sends keys: a name such as enter, or one letter. It returns the
// command of the last one.
func press(model *Model, keys ...string) tea.Cmd {
	special := map[string]rune{
		keyUp: tea.KeyUp, down: tea.KeyDown, "left": tea.KeyLeft,
		"right": tea.KeyRight, enter: tea.KeyEnter,
		escape: tea.KeyEscape, keyTab: tea.KeyTab, "end": tea.KeyEnd,
		"home": tea.KeyHome, keySpace: tea.KeySpace, "pgup": tea.KeyPgUp,
		"pgdown": tea.KeyPgDown,
	}

	var cmd tea.Cmd

	for _, name := range keys {
		msg := tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
		if code, found := special[name]; found {
			msg = tea.KeyPressMsg{Code: code}
		}

		_, cmd = model.Update(msg)
	}

	return cmd
}

func TestView_noFleet(t *testing.T) {
	t.Parallel()

	model := newTestModel(t)
	wantTexts(t, model, "Asking the server.", "localhost:50051")

	model.Update(fleetMsg{
		fleet: nil, err: status.Error(codes.NotFound, "no fleet"),
	})
	wantTexts(t, model, "No station runs. Press s to start one, "+
		"or n to start a fleet.")

	model.Update(fleetMsg{
		fleet: nil, err: status.Error(codes.Unavailable, "refused"),
	})
	wantTexts(t, model, "✕ no answer from localhost:50051", "✕ refused")
}

func TestView_fleet(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)
	wantTexts(t, model,
		"▶ 6 charging", "5x  seed 42", "3 sessions each",
		"Completed         6", "33%", cursor+cp1, "1/6",
		"cp002    wrong-card", "2 of 3 (1 done, 0 failed, 0 ended)",
		"OCPP 2.0.1, card EC000001", "[0] OCPP messages")

	press(model, "1")
	wantTexts(t, model, "[0] Answers of the CSMS",
		"Authorize                 2.0.1 9      1       90 ms     250 ms")
}

func TestView_smallTerminal(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 100)
	model.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	wantTexts(t, model, cursor+cp1, "OCPP messages", "wrong-card")

	press(model, "1")
	wantTexts(t, model, "Aut…", "Longest")

	press(model, "?")
	wantTexts(t, model, "plug in")

	model.Update(tea.WindowSizeMsg{Width: minWidth - 1, Height: minHeight})

	if got := model.render(); !strings.Contains(got, "80 by 24") {
		t.Errorf("got %q, want a request for a larger terminal", got)
	}

	press(model, escape)

	side := model.side
	model.Update(tea.MouseClickMsg{
		X: 1, Y: minHeight - barsHeight, Button: tea.MouseLeft,
	})

	if model.side != side {
		t.Error("a click goes to a pane that does not show")
	}
}

// TestView_hostileText checks that no text of a CSMS reaches the terminal
// with its control characters.
func TestView_hostileText(t *testing.T) {
	t.Parallel()

	state := testFleet(1)
	state.Stations[0].Error = "\x1b]0;title\a\nnext line"

	model := newTestModel(t)
	model.Update(fleetMsg{fleet: state, err: nil})

	if got := screen(t, model); strings.ContainsAny(got, "\x1b\a") {
		t.Errorf("screen holds a control character: %q", got)
	}
}

// An identity can have 48 characters.
func TestView_longIdentity(t *testing.T) {
	t.Parallel()

	state := testFleet(1)
	state.Stations[0].StationId = strings.Repeat("a", 48)

	model := newTestModel(t)
	model.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	model.Update(fleetMsg{fleet: state, err: nil})
	wantTexts(t, model, "aaaa")
}

func TestClean(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]string{
		"cp001 ✓ é":    "cp001 ✓ é",
		"\x1b]0;t\a":   "�]0;t�",
		"a\nb\tc":      "a�b�c",
		"a\u202eb":     "a�b", // turns the direction of the line
		"a\u200bb":     "a�b", // has no width
		"\u009b31mred": "�31mred",
	} {
		if got := clean(text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

// TestCursor moves with the arrows and with the keys of vim.
func TestCursor(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 100)

	for _, test := range []struct{ key, stationID string }{
		{keyUp, cp1},
		{down, cp2},
		{"j", "cp003"},
		{"k", cp2},
		{"pgdown", "cp021"},
		{"pgup", cp2},
		{"end", last},
		{down, last},
		{"g", cp1},
		{"G", last},
		{"home", cp1},
	} {
		press(model, test.key)
		wantTexts(t, model, cursor+test.stationID)
	}
}

func TestPanes(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name  string
		keys  []string
		focus pane
		side  pane
	}{
		{"at the start", nil, stationsPane, stationsPane},
		{"next", []string{"l"}, eventsPane, eventsPane},
		{"around", []string{keyTab, "right"}, fleetPane, fleetPane},
		{"before", []string{"h", "left"}, eventsPane, eventsPane},
		{"number", []string{"3"}, eventsPane, eventsPane},
		{"open", []string{"3", enter}, mainPane, eventsPane},
		{"main", []string{"1", "0"}, mainPane, fleetPane},
		{"back", []string{enter, escape}, stationsPane, stationsPane},
		{"left of main", []string{enter, "h"}, stationsPane, stationsPane},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			model := withFleet(t, 6)
			press(model, test.keys...)

			if model.focus != test.focus || model.side != test.side {
				t.Errorf("focus %d, side %d, want %d, %d",
					model.focus, model.side, test.focus, test.side)
			}

			screen(t, model)
		})
	}
}

func TestZoom(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)

	press(model, "z")
	wantTexts(t, model, "Session Done    Failed  Ended   Step",
		"cp001         2.0.1 2       1       0       0       wait 5m0s")
	wantNone(t, model, "Events")

	press(model, "l")
	wantTexts(t, model, "[3] Events")

	press(model, escape)
	wantTexts(t, model, "[2] Stations")
}

func TestFilter(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 100)

	press(model, "/", "0", "4", "2")
	wantTexts(t, model, "/ 042", cursor+"cp042", "1/1")

	press(model, enter, "p")
	wantTexts(t, model, "plug-in on cp042…", "[2] Stations /042")

	press(model, escape)
	wantTexts(t, model, "42/100")

	press(model, "/", "x", enter, "p")
	wantTexts(t, model, "0/0", "no station is selected")

	press(model, escape, "/", "9", escape)
	wantTexts(t, model, "9/100")

	press(model, "/", "0", "0", enter, "a", "u")
	wantTexts(t, model, "10 ✓", "unplug on 10 stations…")
}

// The selected station stays when it stops to pass the filter. Otherwise the
// next action would go to the station that takes its place.
func TestFilter_stateChanges(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)

	press(model, "/", "c", "h", "a", "r", "g", enter, down)

	state := testFleet(6)
	state.Stations[1].State = ""
	model.Update(fleetMsg{fleet: state, err: nil})
	press(model, "u")
	wantTexts(t, model, "unplug on cp002…", "2/6")

	press(model, "a")
	wantTexts(t, model, "5 ✓") // the filter does not have cp002

	press(model, down)
	wantTexts(t, model, "2/5", marked+" charging  cp003")
}

func TestEvents(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)

	press(model, "3")

	if model.events.Cursor() != 1 {
		t.Error("the cursor is not on the newest event")
	}

	press(model, "/", "6", enter, "3", down)
	wantTexts(t, model, "2/6") // the filter hid the station

	press(model, keyUp)
	wantTexts(t, model, "1/6", "OCPP 2.0.1, card EC000001")

	state := testFleet(6)
	state.Log = append(state.Log, state.GetLog()[1])
	model.Update(fleetMsg{fleet: state, err: nil})

	if model.events.Cursor() != 0 {
		t.Error("a new event moves the cursor of the user")
	}
}

// The server keeps the newest events only.
func TestEvents_oldestDropped(t *testing.T) {
	t.Parallel()

	state := testFleet(1)
	state.Log = nil

	for index := range 5 {
		state.Log = append(state.Log, &vevseapi.FleetEntry{
			Time: timestamppb.New(time.Unix(int64(index), 0)), StationId: cp1,
			Text: "event: reboot",
		})
	}

	model := newTestModel(t)
	model.Update(fleetMsg{fleet: state, err: nil})
	press(model, "3", keyUp)

	for _, test := range []struct{ dropped, want int }{{2, 1}, {1, 0}} {
		next := testFleet(1)
		next.Log = slices.Concat(state.GetLog()[test.dropped:],
			[]*vevseapi.FleetEntry{{Text: "event: car-fault"}})
		state = next

		model.Update(fleetMsg{fleet: state, err: nil})

		if got := model.events.Cursor(); got != test.want {
			t.Errorf("the cursor is on row %d, want %d", got, test.want)
		}
	}
}

// click clicks on the first place of the screen that shows text.
func click(t *testing.T, model *Model, text string) tea.Cmd {
	t.Helper()

	for y, line := range strings.Split(screen(t, model), "\n") {
		before, _, found := strings.Cut(line, text)
		if found {
			_, cmd := model.Update(tea.MouseClickMsg{
				X: lipgloss.Width(before), Y: y, Button: tea.MouseLeft,
			})

			return cmd
		}
	}

	t.Fatalf("screen does not show %q", text)

	return nil
}

func TestMouse(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 100)

	click(t, model, "cp004")
	wantTexts(t, model, cursor+"cp004")

	click(t, model, "cp004") // a second click opens it

	if model.focus != mainPane {
		t.Error("a second click does not open the station")
	}

	click(t, model, "reboot")

	if model.focus != eventsPane || model.selected != cp1 {
		t.Errorf("focus %d on %s", model.focus, model.selected)
	}

	click(t, model, "Completed")
	wantTexts(t, model, "Answers of the CSMS")

	click(t, model, "all keys")
	click(t, model, "unplug")
	wantTexts(t, model, unplugs)

	click(t, model, "all keys")
	click(t, model, "virtual-evse") // beside the menu
	wantNone(t, model, "enter takes")
}

func TestWheel(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 100)
	open(model, cp1)
	arrive(model, 100)

	for _, test := range []struct {
		x, y   int
		button tea.MouseButton
		want   string
	}{
		{width - 2, height / 2, tea.MouseWheelUp, "3 newer below"},
		{width - 2, height / 2, tea.MouseWheelDown, "live"},
		{1, height / 2, tea.MouseWheelDown, cursor + "cp004"},
		{1, height / 2, tea.MouseWheelUp, cursor + cp1},
		{1, height - 3, tea.MouseWheelUp, "OCPP 2.0.1, card EC000001"},
		{1, 1, tea.MouseWheelUp, "live"},
	} {
		model.Update(tea.MouseWheelMsg{
			X: test.x, Y: test.y, Button: test.button,
		})

		if model.traffic == nil {
			open(model, model.selected)
		}

		wantTexts(t, model, test.want)
	}

	press(model, "?")
	model.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})

	if model.menu.grid.Cursor() == none {
		t.Error("the wheel does not move in the menu")
	}
}

// open shows the messages of a station, without a server.
func open(model *Model, stationID string) {
	model.Update(watchMsg(stationID))
}

func TestMark(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)

	press(model, keySpace, keySpace)
	wantTexts(
		t,
		model,
		"2 ✓",
		marked+" charging  cp001",
		marked+" charging  cp002",
		cursor+"cp003",
	)

	press(model, keyUp, keySpace)
	wantTexts(t, model, "1 ✓")

	press(model, "a")
	wantTexts(t, model, "6 ✓")

	press(model, "a")
	wantNone(t, model, marked)

	press(model, "a")
	model.Update(fleetMsg{fleet: nil, err: status.Error(codes.NotFound, "")})
	model.Update(fleetMsg{fleet: testFleet(6), err: nil})
	wantNone(t, model, marked)
}

// Marks of a fleet before must not count: an action on as many stations as
// the fleet has goes to every station.
func TestMark_anotherFleet(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 4)
	press(model, "a")

	next := testFleet(4)
	for index, one := range next.GetStations()[1:] {
		one.StationId = fmt.Sprintf("other%d", index)
	}

	model.Update(fleetMsg{fleet: next, err: nil})
	wantTexts(t, model, "1 ✓")

	whom := model.target()
	if whom.name != "1 station" || !slices.Equal(whom.fleet, []string{cp1}) {
		t.Errorf("an action goes to %+v, want only %s", whom, cp1)
	}
}

// The events select a station while the table of the stations is hidden.
func TestMark_zoomedEvents(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)
	press(model, "3", "z", keyUp, down, keySpace)

	if model.selected != "cp003" || !model.marked[cp2] {
		t.Errorf("selects %s, marks %v, want cp003 and %s", model.selected,
			model.marked, cp2)
	}
}

// A station can appear while the table of the stations is hidden.
func TestMark_zoomedNewStation(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)
	press(model, "0", "z")
	model.selected = "cp006"
	model.Update(fleetMsg{fleet: testFleet(7), err: nil})
	model.toggleMark()

	if model.selected != "cp007" || !model.marked["cp006"] {
		t.Errorf("selects %s, marks %v, want cp007 and cp006",
			model.selected, model.marked)
	}
}

// A speed that the server refuses is no base for the next key.
func TestSpeed_limit(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)
	press(model, "+", "+", "+", "+", "+", "+")
	wantTexts(t, model, "speed 11x…")
	press(model, "-")
	wantTexts(t, model, "speed 9x…")
}

func TestActions(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string
		keys []string
		want string
	}{
		{"cursor", []string{down, "p"}, "plug-in on cp002…"},
		{"marked", []string{keySpace, keySpace, "u"}, "unplug on 2 stations…"},
		{"network", []string{"n"}, "network-down on cp001…"},
		{"one marked", []string{keySpace, "t"}, "token on 1 station…"},
		{"all asks", []string{"a", "f"}, "car-fault on all stations?"},
		{"all, yes", []string{"a", "f", "y"}, "car-fault on all stations…"},
		{"reboot asks", []string{"r"}, "reboot on cp001?"},
		{"reboot, yes", []string{"r", enter}, "reboot on cp001…"},
		{"open station", []string{enter, "f"}, "car-fault on cp001…"},
		{"faster", []string{"+"}, "speed 6x…"},
		{"three steps", []string{"+", "+", "+"}, "speed 8x…"},
		{"slower", []string{"-"}, "speed 4x…"},
		{"stop asks", []string{"S"}, "Stop the fleet"},
		{"stop, yes", []string{"S", "y"}, "stop the fleet…"},
		{"command", []string{":", pause, enter}, "pause on cp001…"},
		{"command field", []string{":", pause}, ": pause"},
		{"suggestion", []string{":", "u", keyTab, enter}, unplugs},
		{
			"wrong command",
			[]string{":", "fly", enter},
			`unknown action "fly"`,
		},
		{"keys", []string{"?"}, "mark all or none"},
		{"from the keys", []string{"?", "j", "j", enter}, "token on cp001…"},
		{"key of the keys", []string{"?", "u"}, unplugs},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			model := withFleet(t, 6)
			press(model, test.keys...)
			wantTexts(t, model, test.want)
		})
	}
}

// The answer to an open question must not go to another fleet.
func TestActions_anotherFleet(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)
	press(model, "a", "f")
	model.Update(fleetMsg{fleet: testFleet(6), err: nil})
	wantTexts(t, model, "car-fault on all stations?")

	model.Update(fleetMsg{fleet: testFleet(5), err: nil})
	press(model, "y")
	wantNone(t, model, "car-fault")
}

// A terminal that is too small shows neither the station nor the question.
func TestActions_smallTerminal(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)
	model.Update(tea.WindowSizeMsg{Width: minWidth - 1, Height: minHeight})

	if press(model, down, "p", "S", "y") != nil {
		t.Error("a key does an action that does not show")
	}

	if press(model, "q") == nil {
		t.Error("the program does not end")
	}

	model.Update(tea.WindowSizeMsg{Width: width, Height: height})
	wantTexts(t, model, "1/6")
	wantNone(t, model, "…")

	press(model, "?")
	model.Update(tea.WindowSizeMsg{Width: minWidth - 1, Height: minHeight})
	press(model, escape)

	if model.menu != nil {
		t.Error("esc leaves the menu open")
	}
}

func TestActions_no(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)
	for _, keys := range [][]string{
		{"r", "n"},
		{"S", escape},
		{":", pause, escape},
		{"?", "?"},
		{"r", down, enter},
	} {
		if cmd := press(model, keys...); cmd != nil {
			t.Errorf("%v: got a command, want none", keys)
		}

		wantNone(t, model, "…")
	}
}

func TestNotice(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 1)
	model.Update(doneMsg{text: "unplug on cp001", err: nil})
	wantTexts(t, model, "done: unplug on cp001")

	model.Update(doneMsg{
		text: "unplug on cp001",
		err:  status.Error(codes.FailedPrecondition, "not up"),
	})
	wantTexts(t, model, "✕ unplug on cp001: not up")
}

// TestSpinner checks that the spinner turns only while a station starts.
func TestSpinner(t *testing.T) {
	t.Parallel()

	starting := testFleet(1)
	starting.Stations[0].State = "starting"

	model := newTestModel(t)

	_, turn := model.Update(fleetMsg{fleet: starting, err: nil})
	if turn == nil {
		t.Fatal("the spinner does not start")
	}

	_, second := model.Update(fleetMsg{fleet: starting, err: nil})
	if second != nil {
		t.Error("a second spinner starts")
	}

	before := screen(t, model)

	_, next := model.Update(model.spinner.Tick())
	if next == nil || screen(t, model) == before {
		t.Error("the spinner does not turn")
	}

	model.Update(fleetMsg{fleet: testFleet(1), err: nil})

	if _, cmd := model.Update(model.spinner.Tick()); cmd != nil {
		t.Error("the spinner goes on")
	}
}

func TestTheme(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 1)
	open(model, cp1)
	arrive(model, 1)

	dark := model.View().Content
	model.Update(tea.BackgroundColorMsg{Color: color.White})

	if model.View().Content == dark {
		t.Error("a light terminal has the colors of a dark one")
	}

	wantTexts(t, model, "Heartbeat {1}")
}

func TestQuit(t *testing.T) {
	t.Parallel()

	for _, keys := range [][]string{{"q"}, {"?", "ctrl+c"}, {"ctrl+c"}} {
		model := withFleet(t, 1)
		press(model, keys[:len(keys)-1]...)

		msg := tea.KeyPressMsg{Code: 'q', Text: "q"}
		if keys[len(keys)-1] == interrupt {
			msg = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
		}

		_, cmd := model.Update(msg)
		if cmd == nil || cmd() != tea.Quit() {
			t.Errorf("%v does not quit", keys)
		}
	}
}

// Two labels that differ only in their end stay apart.
func TestForm_longLabel(t *testing.T) {
	t.Parallel()

	const label = "station-certificate-key"

	model := newTestModel(t)
	model.cfg.Fleet.Fields = append(model.cfg.Fleet.Fields,
		Field{Label: label, Hint: "", Value: "ca.key"})
	model.Update(fleetMsg{fleet: nil, err: status.Error(codes.NotFound, "")})
	press(model, "n")
	wantTexts(t, model, label+" ca.key")
}

// The arrows go through the choices, and the form says what each is.
func TestForm_choices(t *testing.T) {
	t.Parallel()

	model := newTestModel(t)
	model.cfg.CA = Form[[]string]{
		Fields: []Field{{
			Label: "charger", Hint: "the type", Value: "",
			Choices: []Choice{
				{Value: "", About: "as the profile says"},
				{Value: "home-7kw", About: "wall box"},
			},
		}},
		Read:   func(values []string) ([]string, error) { return values, nil },
		Refill: nil,
	}
	model.Update(fleetMsg{fleet: nil, err: nil})

	press(model, "C")
	wantTexts(t, model, "▸ charger     ‹ none ›", "as the profile says")

	press(model, "right", "x")
	wantTexts(t, model, "▸ charger     ‹ home-7kw ›", "wall box")

	press(model, enter)
	wantTexts(t, model, "Files of the CA", "home-7kw")
}

func TestForm_ca(t *testing.T) {
	t.Parallel()

	model := newTestModel(t)
	model.cfg.CA = Form[[]string]{
		Fields: []Field{{Label: "organization", Hint: "", Value: "evcore"}},
		Read:   func(values []string) ([]string, error) { return values, nil },
		Refill: nil,
	}
	model.Update(fleetMsg{fleet: nil, err: nil})

	press(model, "C")
	wantTexts(t, model, "New test CA", "organization")

	press(model, enter)
	wantTexts(t, model, "Files of the CA", "evcore")
}

func TestForm(t *testing.T) {
	t.Parallel()

	model := newTestModel(t)
	press(model, "n")
	wantNone(t, model, "New fleet") // the server did not answer yet

	model.Update(fleetMsg{fleet: nil, err: status.Error(codes.NotFound, "")})
	press(model, "n")
	wantTexts(t, model, "New fleet", "▸ count       6", "number of stations")

	press(model, enter)
	wantTexts(t, model, "✕ no such file")

	press(model, keyTab, "a", ".", "t")
	wantTexts(t, model, "▸ script      a.t", "script to run")

	press(model, down)
	wantTexts(t, model, "▸ script") // the last field

	press(model, keyUp)
	wantTexts(t, model, "▸ count")

	press(model, keyUp)
	wantTexts(t, model, "▸ count") // the first field

	press(model, enter)
	wantNone(t, model, "New fleet")
	wantTexts(t, model, "start the fleet…")

	press(model, "n")
	wantTexts(t, model, "a.t") // the values stay

	press(model, escape)
	wantNone(t, model, "New fleet")
}

// arrive gives the open station count messages.
func arrive(model *Model, count int) {
	arriveFrom(model, time.Unix(0, 0), count)
}

// arriveFrom adds messages of a station that started at the given time. A new
// stream begins with the first message again.
func arriveFrom(model *Model, start time.Time, count int) {
	known := len(model.traffic.messages)
	if model.traffic.isOld {
		known = 0
	}

	batch := make([]message, count)
	for index := range batch {
		number := known + index + 1
		batch[index] = message{
			WatchMessagesResponse: &vevseapi.WatchMessagesResponse{
				Time: timestamppb.New(start.Add(
					time.Duration(number) * time.Second)),
				Sent: true, Text: "",
			},
			Named: ocpplog.Named{
				Action: "Heartbeat", Content: fmt.Sprintf("{%d}", number),
				IsAnswer: false,
			},
		}
	}

	model.Update(trafficMsg{from: model.traffic, messages: batch})
}

func TestStation(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)
	open(model, cp1)
	arrive(model, 1)
	wantTexts(t, model, "OCPP 2.0.1, card EC000001", "> Heartbeat {1}", "live")

	closed := model.traffic

	if press(model, down) == nil {
		t.Error("another station does not open its messages")
	}

	wantTexts(t, model, "card EC000002")
	wantNone(t, model, "Heartbeat")

	open(model, cp1) // the cursor went on before the messages opened

	if model.traffic != nil {
		t.Error("opens the messages of the station before")
	}

	open(model, cp2)
	model.Update(trafficMsg{from: closed, messages: closed.messages})
	wantNone(t, model, "Heartbeat")

	press(model, "1")

	if model.traffic != nil {
		t.Error("the messages stay open behind the answers")
	}
}

func TestStation_scroll(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 1)
	open(model, cp1)
	press(model, enter)
	arrive(model, 60)
	wantTexts(t, model, "{60}")

	press(model, keyUp)
	wantTexts(t, model, "{59}", "1 newer below")
	wantNone(t, model, "{60}")

	arrive(model, 5)
	wantTexts(t, model, "{59}", "6 newer below")

	press(model, "g")
	wantTexts(t, model, "{1}")

	press(model, "G")
	arrive(model, maxMessages)
	wantTexts(t, model, fmt.Sprintf("{%d}", maxMessages+65), "live")

	if got := len(model.traffic.messages); got != maxMessages {
		t.Errorf("keeps %d messages, want %d", got, maxMessages)
	}
}

// The view keeps its place when its size changes.
func TestStation_zoom(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 1)
	open(model, cp1)
	arrive(model, 60)
	press(model, "0", keyUp, keyUp)

	place := model.traffic.view.YOffset()

	press(model, "z")
	wantTexts(t, model, "paused")
	wantNone(t, model, "live")
	press(model, "z")
	arrive(model, 1)

	if got := model.traffic.view.YOffset(); got != place {
		t.Errorf("shows line %d, want %d", got, place)
	}
}

// The messages come back when the station starts again. Until then the screen
// keeps the old ones.
func TestStation_startsAgain(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 1)
	open(model, cp1)
	arrive(model, 3)
	model.Update(trafficMsg{from: model.traffic, messages: nil})
	wantTexts(t, model, "{3}", "no connection to the station")

	model.Update(tickMsg{})
	wantTexts(t, model, "{3}", "connecting to the station")
	wantNone(t, model, "live")

	arrive(model, 1) // the first message of the new stream
	wantTexts(t, model, "{1}")
	wantNone(t, model, "{3}")
}

// The new stream brings the old messages in more than one update. The user
// still gets back to the line that they read.
func TestStation_startsAgainWhileReading(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 1)
	open(model, cp1)
	arrive(model, 60)
	press(model, "0", keyUp, keyUp, keyUp)

	place := model.traffic.view.YOffset()

	model.Update(trafficMsg{from: model.traffic, messages: nil})
	model.Update(tickMsg{})
	arrive(model, 10)
	press(model, "f12") // it moves nothing
	arrive(model, 40)
	arrive(model, 10)

	if got := model.traffic.view.YOffset(); got != place {
		t.Errorf("shows line %d, want %d", got, place)
	}

	arrive(model, 5)
	wantTexts(t, model, "8 newer below")

	press(model, "end")
	arrive(model, 1)
	wantTexts(t, model, "{66}", "live")
}

// A user who goes to the start while the messages come again stays there.
func TestStation_startsAgainThenHome(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 1)
	open(model, cp1)
	arrive(model, 60)
	press(model, "0", keyUp, keyUp, keyUp)

	model.Update(trafficMsg{from: model.traffic, messages: nil})
	model.Update(tickMsg{})
	arrive(model, 10)
	press(model, "home")
	arrive(model, 50)

	if got := model.traffic.view.YOffset(); got != 0 {
		t.Errorf("shows line %d, want 0", got)
	}
}

// The new stream also brings the messages that the screen let go.
func TestStation_startsAgainAfterALongHistory(t *testing.T) {
	t.Parallel()

	const history = maxMessages + maxMessages/2

	model := withFleet(t, 1)
	open(model, cp1)
	arrive(model, history)
	press(model, "0", keyUp, keyUp, keyUp)

	reads := func() string {
		return model.traffic.messages[model.traffic.view.YOffset()].Content
	}
	want := reads()

	model.Update(trafficMsg{from: model.traffic, messages: nil})
	model.Update(tickMsg{})
	arrive(model, history)

	if got := reads(); got != want {
		t.Errorf("shows message %s, want %s", got, want)
	}
}

// A station that started again has other messages, so the line that the user
// read is not among them.
func TestStation_startsAgainWithANewHistory(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 1)
	open(model, cp1)
	arrive(model, 60)
	press(model, "0", keyUp, keyUp, keyUp)

	model.Update(trafficMsg{from: model.traffic, messages: nil})
	model.Update(tickMsg{})
	arriveFrom(model, time.Unix(3600, 0), 100)
	wantTexts(t, model, "{100}", "live")
}

func TestStation_ended(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 1)
	open(model, cp1)
	model.Update(trafficMsg{from: model.traffic, messages: nil})
	wantTexts(t, model, "no connection to the station")

	ended := model.traffic
	model.Update(tickMsg{})

	if model.traffic == ended {
		t.Error("does not open the messages again")
	}

	model.Update(fleetMsg{fleet: nil, err: status.Error(codes.NotFound, "")})
	wantTexts(t, model, "No station runs.")
}

// The answer to a question is for the stations that it was asked for, also
// when a station joins the fleet in the meantime.
func TestCalls_joinsFleet(t *testing.T) {
	t.Parallel()

	alone := testFleet(1)
	joined := testFleet(2)
	model := newTestModel(t)
	model.Update(fleetMsg{fleet: alone, stations: []*vevseapi.StationInfo{
		{StationId: cp1, InFleet: true}, {StationId: cp2},
	}})
	press(model, keySpace, "r")

	if model.menu == nil {
		t.Fatal("no question")
	}

	model.Update(fleetMsg{fleet: joined, stations: []*vevseapi.StationInfo{
		{StationId: cp1, InFleet: true}, {StationId: cp2, InFleet: true},
	}})

	if model.menu != nil {
		t.Error("the question is still open")
	}
}

// A window shows the whole of its longest line, also when the screen is narrow.
func TestOpenText_longLine(t *testing.T) {
	t.Parallel()

	const narrow = 80

	line := strings.Repeat("x", narrow) + "END"
	model := newTestModel(t)
	model.openText("Long", []string{line})
	wantTexts(t, model, line)

	model.Update(tea.WindowSizeMsg{Width: narrow, Height: height})
	wantTexts(t, model, "xEND")
}

// A window keeps its line when the terminal gets another size.
func TestResizeMenu(t *testing.T) {
	t.Parallel()

	model := newTestModel(t)
	// The first line takes two rows on the narrow screen.
	model.openText("Lines", []string{strings.Repeat("x", minWidth), cp2})
	press(model, "down")
	model.Update(tea.WindowSizeMsg{Width: 1, Height: 1})
	model.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})

	row := strings.Join(model.menu.grid.SelectedRow(), "")
	if !strings.Contains(row, cp2) || model.menu.width > minWidth {
		t.Errorf("row %q, width %d", row, model.menu.width)
	}
}

// The last station can end while the user types an action.
func TestCommand_stationIsGone(t *testing.T) {
	t.Parallel()

	model := newTestModel(t)
	model.Update(fleetMsg{stations: []*vevseapi.StationInfo{
		{StationId: cp1, State: string(single), Evses: 1},
	}})
	press(model, ":", "u", "n", "p", "l", "u", "g")
	model.Update(fleetMsg{})
	press(model, enter)

	wantTexts(t, model, "not there any more: cp001")
}

// An action that the user types does not go to another station either.
func TestCommand_otherStation(t *testing.T) {
	t.Parallel()

	model := newTestModel(t)
	model.Update(fleetMsg{stations: []*vevseapi.StationInfo{
		{StationId: cp1, State: string(single), Evses: 1},
		{StationId: cp2, State: string(single), Evses: 1},
	}})
	press(model, ":", "u", "n", "p", "l", "u", "g")
	model.Update(fleetMsg{stations: []*vevseapi.StationInfo{
		{StationId: cp2, State: string(single), Evses: 1},
	}})
	press(model, enter)
	wantTexts(t, model, "not there any more: cp001")
}

// A card that the user types does not go to another station.
func TestToken_stationIsGone(t *testing.T) {
	t.Parallel()

	model := newTestModel(t)
	model.Update(fleetMsg{stations: []*vevseapi.StationInfo{
		{StationId: cp1, State: string(single), Evses: 1},
		{StationId: cp2, State: string(single), Evses: 1},
	}})
	press(model, "t")
	model.Update(fleetMsg{stations: []*vevseapi.StationInfo{
		{StationId: cp2, State: string(single), Evses: 1},
	}})
	press(model, "A", "B", enter)
	wantTexts(t, model, "not there any more: cp001")
}

// An action for an EVSE does not go to another one, when the station starts
// again with fewer of them.
func TestTarget_evseIsGone(t *testing.T) {
	t.Parallel()

	const both = 2

	for key, want := range map[string]string{
		":": "not there any more: cp001",
		"d": "EVSE",
	} {
		model := newTestModel(t)
		model.Update(fleetMsg{stations: []*vevseapi.StationInfo{
			{StationId: cp1, State: string(single), Evses: both},
		}})
		press(model, "e", key)
		model.Update(fleetMsg{stations: []*vevseapi.StationInfo{
			{StationId: cp1, State: string(single), Evses: 1},
		}})

		if model.menu != nil {
			t.Errorf("%s: the question is still open", key)
		}

		press(model, enter)
		wantTexts(t, model, want)
	}
}
