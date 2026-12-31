// SPDX-License-Identifier: MIT

// Package fleet runs a group of up to 100 charging stations that share a
// profile and a script (ADR 0015).
//
// A [Plan] says how many stations there are and what they do. [New] checks
// it, and [Fleet.Run] starts the stations one after the other and runs the
// script on each, once per charging session. Meanwhile [Fleet.Status]
// returns a snapshot, [Fleet.Do] does an action by hand, and
// [Fleet.SetSpeed] changes the speed of the waits.
//
// The stations can speak different OCPP versions (ADR 0017): with
// Plan.Versions, the stations take them in sequence, or at random.
// [Plan.Identities] says which station gets which version. A random draw
// depends only on the seed of the plan.
//
// With Plan.Cars in place of the script, each session draws one of several
// cars, with a script of its own (ADR 0019). [Status] counts the sessions of
// each car.
//
// With security profile 3 each station has a client certificate of its own,
// which the [StationCA] of the plan issues (ADR 0023). With an [Enrolment] the
// CSMS signs it over OCPP, and an [Operator] asks the CSMS to do so (ADR 0026).
//
// The package reads the OCPP messages of the stations to count the sessions:
// a session is completed when the CSMS accepted the start of its transaction
// and answered the end. That is StartTransaction and StopTransaction in OCPP
// 1.6, and TransactionEvent in OCPP 2.0.1 and 2.1. The package sends no
// message and holds no verdict on OCPP rules.
package fleet
