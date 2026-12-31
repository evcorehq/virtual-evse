// SPDX-License-Identifier: MIT

// Package station is the station API: one virtual charging station, driven
// in physical terms.
//
// A [Station] renders the EVerest configuration of its profile into its
// folder, starts EVerest through a runtime backend, and then talks to
// EVerest over MQTT only (ADR 0002). [Station.Start] returns once every
// EVSE can take a session: the EVerest API modules report ready and every
// EVSE reports [Enabled]. Then:
//
//   - [Station.PlugIn], [Station.Unplug], [Station.SetDemand],
//     [Station.Pause], [Station.Resume] and [Station.CarFault] drive the
//     simulated car through the carsim commands (ADR 0006).
//   - [Station.PresentToken] shows an RFID card through
//     auth_token_provider_API.
//   - [Station.Events] streams the session events of every EVSE from
//     evse_manager_consumer_API, and [Station.Messages] the OCPP messages
//     from the log of EVerest.
//   - [Station.RaiseFault] and [Station.ClearFault] break the hardware and
//     repair it (ADR 0025).
//   - [Station.NetworkDown], [Station.DegradeNetwork] and [Station.NetworkUp]
//     cut the connection to the CSMS, make it bad and bring it back, and
//     [Station.Reboot] cuts the power.
//
// The API never sends an OCPP message. EVerest decides which OCPP messages
// a physical event causes, as a real charger would.
//
// The station folder keeps the OCPP databases, so a station started again
// in the same folder is the same station, with its configuration and
// queued messages. A message EVerest has not sent when [Station.Stop] runs
// stays queued for the next start, as on a real charger that loses power.
//
// EVSEs are numbered from 1 and have one connector each, with the same
// number. Methods return errors and never panic, log or exit.
package station
