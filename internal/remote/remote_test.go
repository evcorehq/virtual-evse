//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package remote

import (
	"math"
	"testing"
)

const oneEVSE = 1

func TestEVSENumber(t *testing.T) {
	t.Parallel()

	for evse, want := range map[int]int32{
		oneEVSE: oneEVSE, noEVSE: noEVSE, -oneEVSE: noEVSE,
	} {
		if got := evseNumber(evse); got != want {
			t.Errorf("%d: got %d, want %d", evse, got, want)
		}
	}

	if math.MaxInt > math.MaxInt32 && evseNumber(math.MaxInt) != noEVSE {
		t.Error("a number above int32 must name no EVSE")
	}
}
