// SPDX-License-Identifier: MIT

// Package chance draws the random events of a fleet (ADR 0015).
//
// A [Table] gives each event a percentage: its chance per charging session.
// [Table.Draw] returns the events of one session. The draw depends only on
// the seed, the station and the session, so the same seed gives the same
// events, whatever the timing of the run. The odds of one event do not
// change the draws of another.
//
// A table is a text with one event per line:
//
//	5%   unplug-early
//	2.5% car-fault  # a comment can stand after an event
//
// The package only draws. The package fleet makes the events happen.
package chance
