//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package relay

import "testing"

// A break that was due under the conditions before does not happen: it would
// meet a connection that is new.
func TestLine_during(t *testing.T) {
	t.Parallel()

	way := newLine()
	before := way.set(good())

	var breaks int

	way.during(before, func() { breaks++ })

	now := way.set(good())
	way.during(before, func() { t.Error("a break of the time before") })
	way.during(now, func() { breaks++ })

	const both = 2
	if breaks != both {
		t.Errorf("%d breaks, want %d", breaks, both)
	}
}
