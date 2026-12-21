// SPDX-License-Identifier: MIT

// Package carsim builds the commands of the simulated car in EVerest.
//
// EVerest's EvManager module plays the car. It reads a list of commands,
// separated by ";", on two MQTT topics per connector
// (docs/upstream.md):
//
//   - execute_charging_session starts a new list. EvManager refuses it unless
//     the car is unplugged or plugged in without charging (control pilot
//     state A or B).
//   - modify_charging_session replaces the running list at once.
//
// This package is the only place that knows the command strings
// (ADR 0006). A change upstream touches this package and
// docs/upstream.md, nothing else. The station package sends the
// [Command] values over MQTT; this package does no I/O.
package carsim
