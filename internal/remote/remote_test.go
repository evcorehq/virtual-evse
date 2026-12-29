//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package remote

import (
	"math"
	"testing"
)

const oneEVSE = 1

func TestInt32Of(t *testing.T) {
	t.Parallel()

	for evse, want := range map[int]int32{
		oneEVSE: oneEVSE, noEVSE: noEVSE, -oneEVSE: noEVSE,
	} {
		if got := int32Of(evse); got != want {
			t.Errorf("%d: got %d, want %d", evse, got, want)
		}
	}

	if math.MaxInt > math.MaxInt32 && int32Of(math.MaxInt) != noEVSE {
		t.Error("a number above int32 must name no EVSE")
	}
}
