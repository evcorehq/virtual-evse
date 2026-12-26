// SPDX-License-Identifier: MIT

// Package tui is the terminal interface of vevse (ADR 0013): it shows the
// fleet of a server, starts and stops it, and does actions by hand.
//
// The interface is a client of the gRPC API, as every command of vevse is.
// It asks for the state of the fleet each second, and follows the OCPP
// messages of the selected station. The fleet belongs to the
// server, so it goes on when the interface ends.
//
// The screen has numbered panes, as lazygit. The side panes choose what the
// main pane shows, and the keys of vim, the arrows and the mouse all work.
//
// [Model] is a Bubble Tea model. Its Update takes one message, and every
// call to the server runs in a command, so the screen never waits for one.
package tui
