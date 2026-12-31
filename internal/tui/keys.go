// SPDX-License-Identifier: MIT

package tui

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/viewport"
	"github.com/evcorehq/virtual-evse/script"
)

const (
	enter  = "enter"
	escape = "esc"
	// interrupt ends the program, also while a field has the focus.
	interrupt = "ctrl+c"
)

// act is a key that does an action of a script by hand.
type act struct {
	key.Binding

	action script.Action
}

// keyMap holds the keys. Those that move work as in vim and with the
// arrows.
type keyMap struct {
	up, down, pageUp, pageDown, halfUp, halfDown key.Binding
	first, last                                  key.Binding
	// left, right and numbers go to another panel.
	left, right, numbers key.Binding
	open, back           key.Binding
	// move, act, pick and do stand for those keys in the help.
	move, act, pick, do                 key.Binding
	mark, markAll, filter, zoom         key.Binding
	faster, slower, command, start      key.Binding
	stop, menu, quit, yes, no, complete key.Binding
	// station starts a station and off stops it. fleet is start while there
	// are stations.
	station, off, fleet, evse, script, session key.Binding
	cards, ca, machine, status, actions        key.Binding
	// acts are the actions by hand.
	acts []act
}

func newKeyMap() keyMap {
	bind := func(shown, does string, keys ...string) key.Binding {
		return key.NewBinding(key.WithKeys(keys...),
			key.WithHelp(shown, does))
	}

	return keyMap{
		up:       bind("k", "up", "up", "k"),
		down:     bind("j", "down", "down", "j"),
		pageUp:   bind("pgup", "page up", "pgup", "ctrl+b"),
		pageDown: bind("pgdn", "page down", "pgdown", "ctrl+f"),
		halfUp:   bind("ctrl+u", "half a page up", "ctrl+u"),
		halfDown: bind("ctrl+d", "half a page down", "ctrl+d"),
		first:    bind("g", "first", "home", "g"),
		last:     bind("G", "last", "end", "G"),
		left:     bind("h", "panel before", "left", "h", "shift+tab"),
		right:    bind("l", "next panel", "right", "l", "tab"),
		numbers:  bind("1", "panel", "0", "1", "2", "3"),
		move:     bind("↑↓ jk", "move", "up"),
		act:      bind("A", "actions", "A"),
		pick:     bind("space", "pick more", "space"),
		do:       bind(enter, "do", enter),
		open:     bind(enter, "open", enter),
		back:     bind(escape, "back", escape),
		mark:     bind("space", "mark the station", "space"),
		markAll:  bind("a", "mark all or none", "a"),
		filter:   bind("/", "filter the stations", "/"),
		zoom:     bind("z", "zoom the panel", "z"),
		faster:   bind("+", "faster", "+", "="),
		slower:   bind("-", "slower", "-"),
		command:  bind(":", "any action of a script", ":"),
		start:    bind("n", "new fleet", "n"),
		stop:     bind("S", "stop the fleet", "S"),
		menu:     bind("?", "all keys", "?", "x"),
		quit:     bind("q", "quit, the stations go on", "q", interrupt),
		yes:      bind("y", "yes", "y"),
		no:       bind("n", "no", "n"),
		complete: bind("tab", "complete", "tab"),
		station:  bind("s", "new station", "s"),
		off:      bind("d", "stop the station", "d"),
		fleet:    bind("F", "new fleet", "F"),
		evse:     bind("e", "next EVSE", "e"),
		script:   bind("R", "run a script, or stop it", "R"),
		session:  bind("w", "session events or messages", "w"),
		actions:  bind("A", "list of actions: sessions, faults, network", "A"),
		cards:    bind("i", "stations and cards for the CSMS", "i"),
		ca:       bind("C", "new test CA for the certificates", "C"),
		machine:  bind("m", "load of the machine", "m"),
		status:   bind("c", "status and summary of the fleet", "c"),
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

// table returns the keys that move the cursor of a table.
func (k *keyMap) table() table.KeyMap {
	return table.KeyMap{
		LineUp: k.up, LineDown: k.down,
		PageUp: k.pageUp, PageDown: k.pageDown,
		HalfPageUp: k.halfUp, HalfPageDown: k.halfDown,
		GotoTop: k.first, GotoBottom: k.last,
	}
}

// view returns the keys that scroll a text.
func (k *keyMap) view() viewport.KeyMap {
	return viewport.KeyMap{
		Up: k.up, Down: k.down,
		PageUp: k.pageUp, PageDown: k.pageDown,
		HalfPageUp: k.halfUp, HalfPageDown: k.halfDown,
		Left: key.NewBinding(), Right: key.NewBinding(),
	}
}

// words returns the actions that the field for any action suggests.
func (k *keyMap) words() []string {
	words := make([]string, none, len(k.acts))
	for _, one := range k.acts {
		words = append(words, string(one.action))
	}

	return append(words, string(script.Demand)+space,
		string(script.Pause), string(script.Resume),
		string(script.Fault)+space, string(script.ClearFault),
		string(script.NetworkDegrade)+space)
}

// newHelp returns the drawer of the keys in the footer.
func newHelp(colors *theme) help.Model {
	made := help.New()
	made.ShortSeparator = "   "
	made.Styles = help.Styles{
		Ellipsis: colors.faint,
		ShortKey: colors.key, ShortDesc: colors.faint,
		ShortSeparator: colors.faint,
		FullKey:        colors.key, FullDesc: colors.plain,
		FullSeparator: colors.faint,
	}

	return made
}
