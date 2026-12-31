//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/virtual-evse/internal/tui"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// terminal is a screen that tells when the program wrote a text.
type terminal struct {
	text  string
	seen  strings.Builder
	found chan struct{}
}

func (w *terminal) Write(data []byte) (int, error) {
	before := strings.Contains(w.seen.String(), w.text)

	_, _ = w.seen.Write(data)
	if !before && strings.Contains(w.seen.String(), w.text) {
		close(w.found)
	}

	return len(data), nil
}

const (
	screenWidth  = 100
	screenHeight = 30

	twoStations = 2
	twoEVSEs    = 2
)

// TestTUI starts a fleet in the form, which the flags fill, and quits.
func TestTUI(t *testing.T) {
	t.Parallel()

	addr, stations := serveStations(t)

	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = conn.Close() }()

	// A cobra command without a name holds the flags, as vevse tui does.
	var (
		plan planFlags
		cmd  = &cobra.Command{}
	)

	plan.all(cmd, noEnd)

	err = cmd.ParseFlags([]string{
		argProfile, fleetProfile(t), argCount, countOne, argRamp, noRamp,
	})
	if err != nil {
		t.Fatal(err)
	}

	keys, typed := io.Pipe()
	screen := &terminal{
		text: "starting", seen: strings.Builder{}, found: make(chan struct{}),
	}
	ended := make(chan error)

	go func() {
		ended <- showTUI(t.Context(),
			tuiConfig(conn, addr, cmd.Flags(), &plan),
			tea.WithInput(keys), tea.WithOutput(screen),
			tea.WithWindowSize(screenWidth, screenHeight))
	}()

	press := time.NewTicker(poll)
	defer press.Stop()

	// n does nothing until the server answered, and enter starts the fleet.
	for isUp := false; !isUp; {
		select {
		case <-press.C:
			_, _ = typed.Write([]byte("n\r")) // the reader is the program
		case <-screen.found:
			isUp = true
		case <-time.After(waitLimit):
			t.Fatal("the screen does not show the station")
		}
	}

	bootStation(t, stations)
	awaitStatus(t, addr, "idle")

	_, _ = typed.Write([]byte("q")) // see above

	err = <-ended
	if err != nil {
		t.Error(err)
	}
}

func TestTUI_wrongPlan(t *testing.T) {
	t.Parallel()

	var (
		plan planFlags
		cmd  = &cobra.Command{}
	)

	plan.all(cmd, noEnd)

	cfg := tuiConfig(nil, "", cmd.Flags(), &plan)

	values := valuesOf(cfg.Fleet.Fields)

	_, err := cfg.Fleet.Read(values)
	if !errors.Is(err, errUsage) {
		t.Errorf("without a profile: got %v, want errUsage", err)
	}

	count := fieldAt(t, cfg.Fleet.Fields, flagCount)
	values[count] = "many"

	_, err = cfg.Fleet.Read(values)
	if !errors.Is(err, errUsage) {
		t.Errorf("count %q: got %v, want errUsage", values[count], err)
	}
}

func valuesOf(fields []tui.Field) []string {
	values := make([]string, len(fields))
	for index, field := range fields {
		values[index] = field.Value
	}

	return values
}

func fieldAt(t *testing.T, fields []tui.Field, label string) int {
	t.Helper()

	place := slices.IndexFunc(fields, func(one tui.Field) bool {
		return one.Label == label
	})
	if place < noEnd {
		t.Fatalf("no field %q", label)
	}

	return place
}

// testForms returns the forms of a terminal interface without a server.
func testForms() tui.Config {
	var plan planFlags

	cmd := &cobra.Command{}
	plan.all(cmd, noEnd)

	return tuiConfig(nil, "", cmd.Flags(), &plan)
}

// A config file fills the form, and what the user types then wins.
func TestTUI_configFile(t *testing.T) {
	t.Parallel()

	form := testForms().Fleet
	config := fieldAt(t, form.Fields, flagConfig)

	values := valuesOf(form.Fields)
	values[config] = "no-such-file.yml"

	_, err := form.Refill(values)
	if !errors.Is(err, errUsage) {
		t.Errorf("without the file: got %v, want errUsage", err)
	}

	values[config] = "../../examples/car-park.yml"

	fields, err := form.Refill(values)
	if err != nil {
		t.Fatal(err)
	}

	values = valuesOf(fields)
	if got := values[fieldAt(t, fields, flagCount)]; got != "12" {
		t.Errorf("count: got %q, want 12", got)
	}

	values[fieldAt(t, fields, flagCount)] = "2"

	fields, err = form.Refill(values)
	if fields != nil || err != nil {
		t.Errorf("fills the form again: %v, %v", fields, err)
	}

	plan, err := form.Read(values)
	if err != nil || plan.GetCount() != twoStations ||
		len(plan.GetCars()) == noEnd {
		t.Errorf("got %v, %v, want 2 stations with cars", plan, err)
	}
}

func TestTUI_stationForm(t *testing.T) {
	t.Parallel()

	form := testForms().Station
	values := valuesOf(form.Fields)

	_, err := form.Read(values)
	if !errors.Is(err, errUsage) {
		t.Errorf("without a profile: got %v, want errUsage", err)
	}

	values[fieldAt(t, form.Fields, flagProfile)] = profileFile(t)
	values[fieldAt(t, form.Fields, "relay")] = "true"

	got, err := form.Read(values)
	if err != nil || got.GetProfile().GetStationId() != stationID ||
		!got.GetRelay() {
		t.Errorf("got %v, %v, want %s with a relay", got, err, stationID)
	}
}

func TestTUI_scriptForm(t *testing.T) {
	t.Parallel()

	form := testForms().Script
	values := valuesOf(form.Fields)

	_, err := form.Read(values)
	if !errors.Is(err, errUsage) {
		t.Errorf("without a file: got %v, want errUsage", err)
	}

	values[fieldAt(t, form.Fields, "file")] = "../../examples/session.txt"
	values[fieldAt(t, form.Fields, tui.EVSELabel)] = strconv.Itoa(twoEVSEs)

	got, err := form.Read(values)
	if err != nil || got.EVSE != twoEVSEs || got.Name != "session.txt" ||
		len(got.Steps) == noEnd {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestTUI_cardsForm(t *testing.T) {
	t.Parallel()

	form := testForms().Cards
	values := valuesOf(form.Fields)
	values[fieldAt(t, form.Fields, flagProfile)] = profileFile(t)
	values[fieldAt(t, form.Fields, flagCount)] = "2"

	got, err := form.Read(values)
	if err != nil || len(got) != twoStations {
		t.Errorf("got %q, %v, want 2 lines", got, err)
	}

	values[fieldAt(t, form.Fields, flagCount)] = "101"

	_, err = form.Read(values)
	if !errors.Is(err, errUsage) {
		t.Errorf("101 stations: got %v, want errUsage", err)
	}
}

func TestTUI_caForm(t *testing.T) {
	t.Parallel()

	form, folder := testForms().CA, t.TempDir()
	values := valuesOf(form.Fields)
	values[fieldAt(t, form.Fields, "dir")] = folder

	_, err := form.Read(values)
	if !errors.Is(err, errUsage) {
		t.Errorf("no organization: got %v, want errUsage", err)
	}

	values[fieldAt(t, form.Fields, flagOrganization)] = ownerOfTest

	got, err := form.Read(values)
	if err != nil || !strings.HasPrefix(strings.Join(got, ""),
		filepath.Join(folder, fileStationCA)) {
		t.Errorf("got %q, %v, want the files in %s", got, err, folder)
	}
}

func TestTUI_noServer(t *testing.T) {
	t.Parallel()

	got := runCLI(t, argServer, "127.0.0.1:1", "tui")
	if got.code != exitUnreachable {
		t.Errorf(wrong, got)
	}
}
