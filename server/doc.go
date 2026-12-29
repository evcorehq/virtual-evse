// SPDX-License-Identifier: MIT

// Package server serves the station API and the fleet API over gRPC: it
// implements vevseapi.StationServiceServer on top of the station package
// (ADR 0008, ADR 0013), and vevseapi.FleetServiceServer on top of the fleet
// package (ADR 0015).
//
// A [Server] owns the stations it starts, keyed by station identity. It
// builds each one with the [NewStationFunc] of its [Config], so the
// program that runs it chooses the runtime backend and the folders.
//
// Errors map to gRPC status codes as the .proto file says: a wrong
// argument is InvalidArgument, an unknown station NotFound, a station that
// runs already AlreadyExists, a stopped or a starting one
// FailedPrecondition, EVerest not ready in time DeadlineExceeded, and a
// station that was stopped while it started or rebooted Aborted.
package server
