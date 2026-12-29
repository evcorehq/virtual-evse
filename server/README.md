# server

```go
import "github.com/evcorehq/virtual-evse/server"
```

Package server serves the station API and the fleet API over gRPC: it implements
vevseapi.StationServiceServer on top of the station package (ADR 0008, ADR
0013), and vevseapi.FleetServiceServer on top of the fleet package (ADR 0015).

A [Server] owns the stations it starts, keyed by station identity. It builds
each one with the [NewStationFunc] of its [Config], so the program that runs it
chooses the runtime backend and the folders.

Errors map to gRPC status codes as the .proto file says: a wrong argument is
InvalidArgument, an unknown station NotFound, a station that runs already
AlreadyExists, a stopped or a starting one FailedPrecondition, EVerest not ready
in time DeadlineExceeded, and a station that was stopped while it started or
rebooted Aborted.

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `NewStation` | `NewStationFunc` | NewStation builds each station the server starts. |
| `Machine` | `func(ctx context.Context) (machine.Load, error)` | Machine returns the load of the machine that runs the stations. It limits a fleet to a safe number of stations. Without it a fleet has no such limit, and one station when the plan has no number. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/server#Config) | Config is what a server needs. |
| [`NewStationFunc`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/server#NewStationFunc) | NewStationFunc builds a stopped station. |
| [`Server`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/server#Server) | Server implements vevseapi.StationServiceServer and vevseapi.FleetServiceServer. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/server#New) | New returns a server that runs no station yet. |
| [`Setup`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/server#Setup) | Setup describes a station to build. |
| [`Station`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/server#Station) | Station is one charging station that the server drives. |
| [`APIVersion`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/server#APIVersion) | APIVersion is the version of the gRPC API, the package name of the .proto file. |
| [`ErrNoNewStation`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/server#ErrNoNewStation) | ErrNoNewStation is the error New wraps when Config has no NewStation. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/server).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Config]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/server#Config
[NewStationFunc]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/server#NewStationFunc
[Server]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/server#Server
