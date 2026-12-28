# vevseapi

```go
import "github.com/evcorehq/virtual-evse/vevseapi"
```

Package vevseapi is the Go code that buf generates from
proto/vevse/v1/station.proto: the messages and the gRPC client and server of the
station API (ADR 0008). The .proto file is the contract; read it for the meaning
of each call and field.

A client connects with google.golang.org/grpc and calls
[NewStationServiceClient]. The server package implements [StationServiceServer].

## Example

Drive one charging session on station cp001 of a "vevse serve" that runs on this
host.

```go
package main
```

## Reference

| Name | What it is |
| --- | --- |
| [`FleetServiceClient`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#FleetServiceClient) | FleetServiceClient is the client API for FleetService service. |
| [`FleetServiceServer`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#FleetServiceServer) | FleetServiceServer is the server API for FleetService service. |
| [`StationServiceClient`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#StationServiceClient) | StationServiceClient is the client API for StationService service. |
| [`StationServiceServer`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#StationServiceServer) | StationServiceServer is the server API for StationService service. |
| [`UnsafeFleetServiceServer`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#UnsafeFleetServiceServer) | UnsafeFleetServiceServer may be embedded to opt out of forward compatibility for this service. |
| [`UnsafeStationServiceServer`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#UnsafeStationServiceServer) | UnsafeStationServiceServer may be embedded to opt out of forward compatibility for this service. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `pkgreadme`._

[NewStationServiceClient]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#NewStationServiceClient
[StationServiceServer]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#StationServiceServer
