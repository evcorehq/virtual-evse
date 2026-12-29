//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package main

import "testing"

func TestImageOf(t *testing.T) {
	t.Parallel()

	const (
		ofMain    = "ghcr.io/evcorehq/virtual-evse:main"
		ofRelease = "ghcr.io/evcorehq/virtual-evse:0.2.0"
	)

	for version, want := range map[string]string{
		"v0.2.0":                               ofRelease,
		"v0.2.0+dirty":                         ofMain,
		"v0.2.1-0.20261229111128-2ed25a7ee9c9": ofMain,
		"(devel)":                              ofMain,
		unknownVersion:                         ofMain,
		"":                                     ofMain,
	} {
		if got := imageOf(version); got != want {
			t.Errorf("%q: got %s, want %s", version, got, want)
		}
	}
}
