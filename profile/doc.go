// SPDX-License-Identifier: MIT

// Package profile describes one virtual charging station: its OCPP version,
// its identity, the CSMS it connects to, its security profile and its EVSEs.
//
// A [Profile] is the input of the config renderer
// (github.com/evcorehq/virtual-evse/render). [Profile.Validate] checks it
// before anything starts, so a wrong profile fails early with an error that
// names the field.
package profile
