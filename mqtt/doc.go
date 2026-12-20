// SPDX-License-Identifier: MIT

// Package mqtt names the EVerest MQTT topics that virtual-evse uses.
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
// The MQTT client comes in roadmap phase 3, with a decision on the client
// library. This package names the car command topics only; what each
// command sends belongs to the carsim package.
package mqtt
