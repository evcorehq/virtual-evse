// SPDX-License-Identifier: MIT

// Package server serves the station API over gRPC: it implements
// vevseapi.StationServiceServer on top of the station package (ADR 0008,
// ADR 0013).
//
// A [Server] owns the stations it starts, keyed by station identity. It
// builds each one with the [NewStationFunc] of its [Config], so the
// program that runs it chooses the runtime backend and the folders.
//
// Errors map to gRPC status codes as the .proto file says: a wrong
// argument is InvalidArgument, an unknown station NotFound, a station that
// runs already AlreadyExists, a stopped one FailedPrecondition, and
// EVerest not ready in time DeadlineExceeded.
package server
