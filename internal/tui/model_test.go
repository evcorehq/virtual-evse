//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package tui

import (
	"errors"
	"fmt"
	"image/color"
	"regexp"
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
	width  = 100
	height = 30
	// cursor stands before the selected station.
	cursor = "▸   "
	marked = "✓ cp"

	cp1      = "cp001"
	cp2      = "cp002"
	down     = "down"
	keySpace = "space"
	pause    = "pause"
)

// styling matches the sequences that set colors.
var styling = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

var errPlan = errors.New("no such file")

// newTestModel returns a model without a server. The tests do not run the
// commands that would call it.
func newTestModel(t *testing.T) *Model {
	t.Helper()

	model := NewModel(t.Context(), Config{
		Fleets: nil, Stations: nil, Server: "localhost:50051",
		Fields: []Field{
			{Label: "count", Hint: "number of stations", Value: "6"},
			{Label: "script", Hint: "script to run", Value: ""},
		},
		Plan: func(values []string) (*vevseapi.StartFleetRequest, error) {
			if values[1] == "" {
				return nil, errPlan
			}

			return &vevseapi.StartFleetRequest{Script: values[1]}, nil
		},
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
			Completed: 1,
		}
	}

	return &vevseapi.Fleet{
		Speed: 5, Sessions: 3, Seed: 42, Stations: stations,
		Answers: []*vevseapi.FleetAnswers{{
			Action: "Authorize", Count: 9, Refused: 1,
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

func wantTexts(t *testing.T, model *Model, texts ...string) {
	t.Helper()

	shown := screen(t, model)
	for _, text := range texts {
		if !strings.Contains(shown, text) {
			t.Errorf("screen does not show %q:\n%s", text, shown)
		}
	}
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
		arrowUp: tea.KeyUp, down: tea.KeyDown, "left": tea.KeyLeft,
		"right": tea.KeyRight, enter: tea.KeyEnter,
		escape: tea.KeyEscape, "tab": tea.KeyTab, "end": tea.KeyEnd,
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
	wantTexts(t, model, "No fleet runs. Press n to start one.")

	model.Update(fleetMsg{
		fleet: nil, err: status.Error(codes.Unavailable, "refused"),
	})
	wantTexts(t, model, "✕ no answer from localhost:50051", "✕ refused")
}

func TestView_fleet(t *testing.T) {
	t.Parallel()

	wantTexts(t, withFleet(t, 6),
		"▶ 6 charging", "5x  seed 42", "3 each", "Completed         6",
		"Authorize                 9     1       90 ms   250 ms",
		"33%",
		cursor+cp1, "1 of 6", "cp002         event: wrong-card")
}

func TestView_smallTerminal(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 100)
	model.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	wantTexts(t, model, cursor+cp1, "Longest")

	press(model, enter)
	wantTexts(t, model, "OCPP messages")

	model.Update(tea.WindowSizeMsg{Width: minWidth - 1, Height: minHeight})

	if got := model.render(); !strings.Contains(got, "80 by 24") {
		t.Errorf("got %q, want a request for a larger terminal", got)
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

func TestCursor(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 100)

	for _, test := range []struct{ key, stationID string }{
		{arrowUp, cp1},
		{down, cp2},
		{"pgdown", "cp013"},
		{"pgup", cp2},
		{"end", "cp100"},
		{down, "cp100"},
		{"home", cp1},
	} {
		press(model, test.key)
		wantTexts(t, model, cursor+test.stationID)
	}
}

func TestMark(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)

	press(model, keySpace, keySpace)
	wantTexts(t, model, "2 marked", "✓ cp001", "✓ cp002", cursor+"cp003")

	press(model, arrowUp, keySpace)
	wantTexts(t, model, "1 marked")

	press(model, "a")
	wantTexts(t, model, "6 marked")

	press(model, "a")
	wantNone(t, model, marked)

	press(model, "a")
	model.Update(fleetMsg{fleet: nil, err: status.Error(codes.NotFound, "")})
	model.Update(fleetMsg{fleet: testFleet(6), err: nil})
	wantNone(t, model, marked)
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
		{
			"open station",
			[]string{keySpace, enter, "f"},
			"car-fault on cp002…",
		},
		{"faster", []string{"+"}, "speed 6x…"},
		{"slower", []string{"-"}, "speed 4x…"},
		{"stop asks", []string{"S"}, "Stop the fleet"},
		{"stop, yes", []string{"S", "y"}, "stop the fleet…"},
		{"command", []string{":", pause, enter}, "pause on cp001…"},
		{"command field", []string{":", pause}, ": pause"},
		{"suggestion", []string{":", "c", "tab", enter}, "car-fault on cp001…"},
		{
			"wrong command",
			[]string{":", "fly", enter},
			`unknown action "fly"`,
		},
		{"help", []string{"?"}, "mark all or none"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			model := withFleet(t, 6)
			press(model, test.keys...)
			wantTexts(t, model, test.want)
		})
	}
}

func TestActions_no(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)
	for _, keys := range [][]string{
		{"r", "x"}, {"S", escape}, {":", pause, escape}, {"?", "p"},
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

	_, next := model.Update(turn())
	if next == nil || screen(t, model) == before {
		t.Error("the spinner does not turn")
	}

	model.Update(fleetMsg{fleet: testFleet(1), err: nil})

	if _, cmd := model.Update(turn()); cmd != nil {
		t.Error("the spinner goes on")
	}
}

func TestTheme(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 1)
	press(model, enter)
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

	press(model, "tab", "a", ".", "t")
	wantTexts(t, model, "▸ script      a.t", "script to run")

	press(model, down)
	wantTexts(t, model, "▸ script") // the last field

	press(model, arrowUp)
	wantTexts(t, model, "▸ count")

	press(model, arrowUp)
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
	batch := make([]message, count)
	for index := range batch {
		number := len(model.traffic.messages) + index + 1
		batch[index] = message{
			WatchMessagesResponse: &vevseapi.WatchMessagesResponse{
				Time: timestamppb.Now(), Sent: true, Text: "",
			},
			Named: ocpplog.Named{
				Action: "Heartbeat", Content: fmt.Sprintf("{%d}", number),
			},
		}
	}

	model.Update(trafficMsg{from: model.traffic, messages: batch})
}

func TestStation(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 6)
	press(model, enter)
	arrive(model, 1)
	wantTexts(t, model, "EC000001", "2 of 3", "1 done, 0 failed, 0 ended",
		"event: reboot", "> Heartbeat {1}", "live")
	wantNone(t, model, "event: wrong-card") // of another station

	closed := model.traffic

	press(model, "right")
	wantTexts(t, model, "EC000002", "event: wrong-card")
	model.Update(trafficMsg{from: closed, messages: closed.messages})
	wantNone(t, model, "Heartbeat")

	press(model, "left")
	wantTexts(t, model, "EC000001")

	if cmd := press(model, "left"); cmd != nil {
		t.Error("left of the first station opens a station")
	}

	press(model, escape)
	wantTexts(t, model, "Answers of the CSMS")
}

func TestStation_scroll(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 1)
	press(model, enter)
	arrive(model, 60)
	wantTexts(t, model, "{60}")

	press(model, arrowUp)
	wantTexts(t, model, "{59}", "1 newer below")
	wantNone(t, model, "{60}")

	arrive(model, 5)
	wantTexts(t, model, "{59}", "6 newer below")

	press(model, "home")
	wantTexts(t, model, "{1}")

	press(model, "end")
	arrive(model, maxMessages)
	wantTexts(t, model, fmt.Sprintf("{%d}", maxMessages+65), "live")

	if got := len(model.traffic.messages); got != maxMessages {
		t.Errorf("keeps %d messages, want %d", got, maxMessages)
	}
}

func TestStation_ended(t *testing.T) {
	t.Parallel()

	model := withFleet(t, 1)
	press(model, enter)
	model.Update(trafficMsg{from: model.traffic, messages: nil})
	wantTexts(t, model, "no connection to the station")

	ended := model.traffic
	model.Update(tickMsg{})

	if model.traffic == ended {
		t.Error("does not open the messages again")
	}

	model.Update(fleetMsg{fleet: nil, err: status.Error(codes.NotFound, "")})
	wantTexts(t, model, "No fleet runs.")
}
