# remote

```go
import "github.com/evcorehq/virtual-evse/internal/remote"
```

Only this module can import this package.

Package remote drives one station of a vevse server over the gRPC API
(vevse.v1.StationService), with the methods of station.Station.

So a script or the terminal interface drives a station of a server the same way
as one in its own process. Each call has a deadline of its own, except Reboot,
Events and Messages, which end with the context of the caller. An error keeps
the gRPC status of the server.

## Reference

| Name | What it is |
| --- | --- |
| [`DemandOf`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/remote#DemandOf) | DemandOf returns the demand as the API has it. |
| [`Station`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/remote#Station) | Station is one started station of a vevse server. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/remote#New) | New returns the station with the identity id. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/remote).
This package is part of [`virtual-evse`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
