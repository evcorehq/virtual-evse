# testutil

```go
import "github.com/evcorehq/virtual-evse/internal/testutil"
```

Only this module can import this package.

Package testutil holds the hand-written fakes that the server and CLI tests use
in place of EVerest (docs/testing.md section 1): a Runtime that records its
calls and a Bus that answers like the EVerest API modules.

## Reference

| Name | What it is |
| --- | --- |
| [`Event`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testutil#Event) | Event returns a session event message of an EVSE. |
| [`Bus`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testutil#Bus) | Bus answers a new heartbeat subscription with the heartbeats of token_api and of evse_api_1 to evse_api_N, and a new event subscription with Enabled for every EVSE. |
| [`NewBus`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testutil#NewBus) | NewBus returns a bus for a station with evses EVSEs. |
| [`Runtime`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testutil#Runtime) | Runtime records Start and Stop and does nothing else. |
| [`Stations`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testutil#Stations) | Stations builds stations on fakes, in folders under dir, and keeps the bus of each one by station identity. |
| [`NewStations`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testutil#NewStations) | NewStations returns a station factory for the folder dir. |
| [`EventsFilter`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testutil#EventsFilter) | EventsFilter is the filter the station subscribes to for events. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/testutil).
This package is part of [`virtual-evse`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
