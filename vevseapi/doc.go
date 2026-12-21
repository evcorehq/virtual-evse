// SPDX-License-Identifier: MIT

// Package vevseapi is the Go code that buf generates from
// proto/vevse/v1/station.proto: the messages and the gRPC client and
// server of the station API (ADR 0008). The .proto file is the contract;
// read it for the meaning of each call and field.
//
// A client connects with google.golang.org/grpc and calls
// [NewStationServiceClient]. The server package implements
// [StationServiceServer].
package vevseapi
