// SPDX-License-Identifier: MIT

// Package mqtt names the EVerest MQTT topics that virtual-evse uses, and
// holds the small MQTT client that talks to the EVerest broker.
//
// EVerest modules talk over MQTT. virtual-evse drives a station through two
// kinds of topics (docs/upstream.md):
//
//   - The versioned EVerest API: everest_api/1/{api_type}/{module_id}/
//     followed by e2m (EVerest to module) or m2e (module to EVerest) and the
//     message name. [APITopic] builds these.
//   - The simulated car of the EvManager module:
//     everest_external/nodered/{connector_id}/carsim/cmd/... [CarTopic]
//     builds these.
//
// [Client] is an MQTT 3.1.1 client written on the standard library, with
// QoS 0 only: publish, subscribe with wildcards ([Match]) and keep alive.
// The broker runs beside EVerest on the same host or in the same
// container, so QoS 0 loses nothing in practice, and a client library from
// outside the standard library is not needed. This package names the car
// command topics only; what each command sends belongs to the carsim
// package.
package mqtt
