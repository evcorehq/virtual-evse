//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package script_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/evcorehq/virtual-evse/script"
)

func parse(t *testing.T, text string) script.Script {
	t.Helper()

	steps, err := script.Parse(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}

	return steps
}

func TestParse_everyAction(t *testing.T) {
	t.Parallel()

	const first = 0

	const text = "# a comment\r\n\r\nplug-in\r\n  token\n" +
		"token\tAABBCCDD\ntoken 0A1B MacAddress\ndemand 6.5 1\npause\n" +
		"resume\ncar-fault\nnetwork-down\nnetwork-up\nreboot\nwait 1m30s\n" +
		"wait-for ChargingStarted 60s\nunplug\nfault emergency-stop\n" +
		"clear-fault emergency-stop\nclear-fault\nnetwork-degrade silent\n" +
		"network-degrade break-every=30s rate=500 delay=2s"

	want := []string{
		"plug-in", "token", "token AABBCCDD", "token 0A1B MacAddress",
		"demand 6.5 1", "pause", "resume", "car-fault",
		"network-down", "network-up", "reboot", "wait 1m30s",
		"wait-for ChargingStarted 1m0s", "unplug", "fault emergency-stop",
		"clear-fault emergency-stop", "clear-fault", "network-degrade silent",
		"network-degrade delay=2s rate=500 break-every=30s",
	}

	steps := parse(t, text)
	got := make([]string, len(steps))

	for index, step := range steps {
		got[index] = step.String()
	}

	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	const thirdLine = 3
	if line := steps[first].Line; line != thirdLine {
		t.Errorf("the first step is on line %d, want 3", line)
	}
}

func TestParse_namesTheLine(t *testing.T) {
	t.Parallel()

	const (
		tooLong     = 37
		tooLongLine = 64 << 10
	)

	longToken := "token " + strings.Repeat("A", tooLong)

	//nolint:gosec // cards of a test, not credentials
	for line, want := range map[string]string{
		"dance":                          `unknown action "dance"`,
		strings.Repeat("A", tooLongLine): "token too long", // of the scanner

		"plug-in 1":                `write it as "plug-in"`,
		"fault":                    `write it as "fault NAME"`,
		"fault rust":               `unknown fault "rust"`,
		"network-degrade":          `write it as "network-degrade [delay=`,
		"network-degrade delay=2":  `"delay=2" is not delay=2s, rate=500`,
		"network-degrade fast":     `"fast" is not delay=2s, rate=500`,
		"network-degrade delay=0s": `it has no problem`,
		"network-degrade silent=1": `"silent=1" is not delay=2s`,
		"token A B":                `type "B"`,
		"token A MacAddress C":     `write it as "token [ID [TYPE]]"`,
		longToken:                  `value longer than 36`,
		"demand 16":                `write it as "demand AMPERE PHASES"`,
		"demand x 3":               `parsing "x": invalid syntax: ampere`,
		"demand 16 2":              "Phases 2 is not 1 or 3",
		"wait":                     `write it as "wait DURATION"`,
		"wait 30":                  `"30" is not a duration`,
		"wait -1s":                 `"-1s" is not a duration`,
		"wait-for ChargingStarted": `write it as "wait-for EVENT DURATION"`,
		"wait-for Charging 60s":    `unknown event "Charging"`,
		"wait-for Authorized 0s":   `"0s" is not a duration`,
		"network-down 30s":         `write it as "network-down"`,
	} {
		_, err := script.Parse(strings.NewReader("plug-in\n" + line))
		if !errors.Is(err, script.ErrInvalid) ||
			!strings.HasPrefix(err.Error(), "line 2: ") ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want line 2 and %q", line, err, want)
		}
	}
}

func TestParse_noAction(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"", "\n\n", "# only a comment"} {
		_, err := script.Parse(strings.NewReader(text))
		if !errors.Is(err, script.ErrInvalid) {
			t.Errorf("%q: got %v, want ErrInvalid", text, err)
		}
	}
}

// FuzzParse checks that a script that parses prints as a script with the
// same steps.
func FuzzParse(f *testing.F) {
	f.Add("plug-in\ntoken A\nwait 30s\nwait-for ChargingStarted 1m\nunplug")
	f.Add("# x\r\ndemand 1e2 3\n\n\treboot")

	f.Fuzz(func(t *testing.T, text string) {
		steps, err := script.Parse(strings.NewReader(text))
		if err != nil && !errors.Is(err, script.ErrInvalid) {
			t.Errorf("%q: got %v, want ErrInvalid", text, err)
		}

		checkSteps(t, steps) // none when the script does not parse
	})
}

func checkSteps(t *testing.T, steps script.Script) {
	t.Helper()

	for _, step := range steps {
		again, err := script.ParseStep(step.String())

		again.Line = step.Line
		if err != nil || again != step {
			t.Errorf("%q: got %+v, %v, want %+v", step, again, err, step)
		}
	}
}
