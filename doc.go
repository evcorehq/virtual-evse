// SPDX-License-Identifier: MIT

// Package virtualevse runs a virtual charging station: the upstream EVerest
// stack with simulated hardware, driven through a Go station API.
//
// To run a station, use the command vevse. To drive one from another program,
// use its gRPC API, [github.com/evcorehq/virtual-evse/vevseapi]. This root
// package holds no code.
//
// # One station
//
//   - [github.com/evcorehq/virtual-evse/profile] describes a station.
//   - [github.com/evcorehq/virtual-evse/station] runs it: it starts EVerest,
//     plugs cars in and shows cards.
//   - [github.com/evcorehq/virtual-evse/render] turns the profile into EVerest
//     configuration files.
//   - [github.com/evcorehq/virtual-evse/backend] starts and stops EVerest as
//     processes.
//   - [github.com/evcorehq/virtual-evse/container] runs a station in a
//     container of its own.
//   - [github.com/evcorehq/virtual-evse/mqtt] names the EVerest MQTT topics,
//     and has a small MQTT client.
//   - [github.com/evcorehq/virtual-evse/carsim] builds the commands of the
//     simulated car.
//
// # Many stations
//
//   - [github.com/evcorehq/virtual-evse/fleet] runs a group of stations with
//     one script.
//   - [github.com/evcorehq/virtual-evse/script] reads and runs that script.
//   - [github.com/evcorehq/virtual-evse/chance] draws the random events.
//   - [github.com/evcorehq/virtual-evse/pace] shortens the waits.
//   - [github.com/evcorehq/virtual-evse/machine] tells how many stations the
//     computer can run.
//   - [github.com/evcorehq/virtual-evse/server] serves the gRPC API.
//
// # More
//
// docs/design.md describes the parts, and docs/roadmap.md the phases.
package virtualevse
