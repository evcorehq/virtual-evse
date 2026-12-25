// SPDX-License-Identifier: MIT

package tui

import (
	"charm.land/bubbles/v2/key"
	"github.com/evcorehq/virtual-evse/script"
)

const (
	enter   = "enter"
	escape  = "esc"
	arrowUp = "up"
	// interrupt ends the program, also while a field has the focus.
	interrupt = "ctrl+c"
)

// act is a key that does an action of a script by hand.
type act struct {
	key.Binding

	action script.Action
}

// keyMap holds the keys.
type keyMap struct {
	up, down, pageUp, pageDown, first, last key.Binding
	// move stands for the arrows in the help.
	move, scroll, open, back, mark, markAll key.Binding
	// turn stands for left and right in the help.
	turn, left, right            key.Binding
	faster, slower, command      key.Binding
	start, stop, help, quit, yes key.Binding
	// acts are the actions by hand.
	acts []act
}

func newKeyMap() keyMap {
	bind := func(shown, does string, keys ...string) key.Binding {
		return key.NewBinding(key.WithKeys(keys...),
			key.WithHelp(shown, does))
	}

	return keyMap{
		up:       bind("↑", "one up", arrowUp, "k"),
		down:     bind("↓", "down", "down", "j"),
		pageUp:   bind("pgup", "page up", "pgup"),
		pageDown: bind("pgdn", "page down", "pgdown"),
		first:    bind("home", "first", "home"),
		last:     bind("end", "last", "end"),
		move:     bind("↑↓", "move", arrowUp),
		scroll:   bind("↑↓", "scroll", arrowUp),
		open:     bind(enter, "open", enter),
		back:     bind(escape, "back", escape),
		mark:     bind("space", "mark", "space"),
		markAll:  bind("a", "mark all or none", "a"),
		turn:     bind("←→", "station", "left"),
		left:     bind("←", "station before", "left", "h"),
		right:    bind("→", "station after", "right", "l"),
		faster:   bind("+", "faster", "+", "="),
		slower:   bind("-", "slower", "-"),
		command:  bind(":", "any action", ":"),
		start:    bind("n", "new fleet", "n"),
		stop:     bind("S", "stop the fleet", "S"),
		help:     bind("?", "help", "?"),
		quit:     bind("q", "quit", "q", interrupt),
		yes:      bind("y", "yes", "y", enter),
		acts: []act{
			{bind("p", "plug in", "p"), script.PlugIn},
			{bind("t", "show the card", "t"), script.Token},
			{bind("u", "unplug", "u"), script.Unplug},
			{bind("f", "car fault", "f"), script.CarFault},
			{bind("n", "network down", "n"), script.NetworkDown},
			{bind("N", "network up", "N"), script.NetworkUp},
			{bind("r", "reboot", "r"), script.Reboot},
		},
	}
}
