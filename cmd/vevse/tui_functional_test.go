//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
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
	// countField is the place of --count in the form.
	countField = 0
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

	values := make([]string, len(cfg.Fields))
	for index, field := range cfg.Fields {
		values[index] = field.Value
	}

	_, err := cfg.Plan(values)
	if !errors.Is(err, errUsage) {
		t.Errorf("without a profile: got %v, want errUsage", err)
	}

	values[countField] = "many"

	_, err = cfg.Plan(values)
	if !errors.Is(err, errUsage) {
		t.Errorf("count %q: got %v, want errUsage", values[countField], err)
	}
}

func TestTUI_noServer(t *testing.T) {
	t.Parallel()

	got := runCLI(t, argServer, "127.0.0.1:1", "tui")
	if got.code != exitUnreachable {
		t.Errorf(wrong, got)
	}
}
