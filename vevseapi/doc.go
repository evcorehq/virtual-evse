// SPDX-License-Identifier: MIT

// Package vevseapi is the Go code that buf generates from the protos in
// proto/vevse/v1: the messages, and the gRPC clients and servers of the
// station API (station.proto, ADR 0008) and of the fleet API (fleet.proto,
// ADR 0015). The .proto files are the contract; read them for the meaning of
// each call and field.
//
// A client connects with google.golang.org/grpc and calls
// [NewStationServiceClient] or [NewFleetServiceClient]. The server package
// implements [StationServiceServer] and [FleetServiceServer].
package vevseapi
