//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package station_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/evcorehq/virtual-evse/station"
)

// longestToken is the longest value EVerest accepts (IdToken value,
// maxLength 36, types/authorization.yaml).
const longestToken = 36

const (
	card    = "AABBCCDD"
	tooLong = longestToken + 1
)

func TestTokenValidate(t *testing.T) {
	t.Parallel()

	valid := []station.Token{
		{Value: card, Type: station.TokenISO14443},
		{Value: strings.Repeat("A", longestToken), Type: station.TokenCentral},
		{Value: "1234", Type: station.TokenKeyCode},
	}
	for _, token := range valid {
		err := token.Validate()
		if err != nil {
			t.Errorf("%+v: %v", token, err)
		}
	}

	invalid := []station.Token{
		{Value: "", Type: station.TokenISO14443},
		{Value: strings.Repeat("A", tooLong), Type: station.TokenLocal},
		{Value: card, Type: "RFID"},
		{Value: card, Type: ""},
	}
	for _, token := range invalid {
		err := token.Validate()
		if !errors.Is(err, station.ErrInvalidToken) {
			t.Errorf("%+v: got %v, want ErrInvalidToken", token, err)
		}
	}
}
