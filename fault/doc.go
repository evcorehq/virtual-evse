// SPDX-License-Identifier: MIT

// Package fault names the faults that the hardware of a station can have, and
// builds the MQTT messages that raise and clear them in EVerest.
//
// EVerest then reports a fault to the CSMS as its OCPP version says: with a
// StatusNotification in OCPP 1.6, and with a NotifyEvent and a
// StatusNotification in 2.0.1 and 2.1. A fault that stops the station also
// interrupts the charge, until it is cleared.
//
// The simulated power board (YetiSimulator) raises the faults of the board and
// of the power meter itself. It knows those of the connector lock too, but does
// not raise them. For these, the messages are the ones that the board would
// send to the other modules of EVerest (ADR 0025, docs/upstream.md).
//
// This package does no I/O: the station package sends the [Command] values.
package fault
