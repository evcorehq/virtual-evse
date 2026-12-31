//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"io"
	"testing"

	"github.com/evcorehq/virtual-evse/internal/tui"
	"github.com/spf13/cobra"
)

// inTUI names the key of the terminal interface for each command, or says why
// it has none. The CLI and the terminal interface have the same operations
// (ADR 0024), so a new command needs a key too.
func inTUI() map[string]string {
	const (
		field   = ":" // the field for any action of a script
		actions = "A" // the list of actions
	)

	return map[string]string{
		"vevse ca create":       "C",
		"vevse charger list":    "s", // the choices of the form
		"vevse fault clear":     actions,
		"vevse fault kinds":     actions,
		"vevse fault list":      actions,
		"vevse fault raise":     actions,
		"vevse network degrade": actions,
		"vevse network status":  actions,
		"vevse evse car-fault":  "f",
		"vevse evse demand":     field,
		"vevse evse pause":      field,
		"vevse evse plug-in":    "p",
		"vevse evse resume":     field,
		"vevse evse unplug":     "u",
		"vevse events":          "w",
		"vevse fleet do":        field,
		"vevse fleet list":      "i",
		"vevse fleet machine":   "m",
		"vevse fleet run":       "n", // with a number of sessions
		"vevse fleet speed":     "+",
		"vevse fleet start":     "F",
		"vevse fleet status":    "c",
		"vevse fleet stop":      "S",
		"vevse messages":        "enter",
		"vevse network down":    "n",
		"vevse network up":      "N",
		"vevse run":             "R",
		"vevse station list":    "enter", // the stations are on the screen
		"vevse station reboot":  "r",
		"vevse station start":   "s",
		"vevse station stop":    "d",
		"vevse token present":   "t",
		"vevse version":         "?", // the title of the keys has it
	}
}

// ownProgram has the commands that are no operation on a station.
func ownProgram() map[string]bool {
	return map[string]bool{"vevse serve": true, "vevse tui": true}
}

// leaves returns the commands below cmd that have none of their own.
func leaves(cmd *cobra.Command) []string {
	if !cmd.HasSubCommands() {
		return []string{cmd.CommandPath()}
	}

	var paths []string
	for _, one := range cmd.Commands() {
		paths = append(paths, leaves(one)...)
	}

	return paths
}

func TestParity(t *testing.T) {
	t.Parallel()

	keys, known := tui.Keys(), inTUI()
	root := newRoot(&options{server: "", output: outputText, out: io.Discard})

	for _, path := range leaves(root) {
		if keys[known[path]] == "" && !ownProgram()[path] {
			t.Errorf("%s has no key in the terminal interface", path)
		}

		delete(known, path)
	}

	for path := range known {
		t.Errorf("%s is no command", path)
	}
}
