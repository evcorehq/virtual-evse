# tui

```go
import "github.com/evcorehq/virtual-evse/internal/tui"
```

Only this module can import this package.

Package tui is the terminal interface of vevse (ADR 0013): it shows the fleet of
a server, starts and stops it, and does actions by hand.

The interface is a client of the gRPC API, as every command of vevse is. It asks
for the state of the fleet each second, and follows the OCPP messages of the
selected station. The fleet belongs to the server, so it goes on when the
interface ends.

The screen has numbered panes, as lazygit. The side panes choose what the main
pane shows, and the keys of vim, the arrows and the mouse all work.

[Model] is a Bubble Tea model. Its Update takes one message, and every call to
the server runs in a command, so the screen never waits for one.

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `Fleets` | `vevseapi.FleetServiceClient` | Fleets and Stations are the API of the server. |
| `Stations` | `vevseapi.StationServiceClient` |  |
| `Server` | `string` | Server is the address that the header names. |
| `Fields` | `[]Field` | Fields are the fields of the form that starts a fleet. |
| `Plan` | `func(values []string) (*vevseapi.StartFleetRequest, error)` | Plan makes the plan of a fleet from the values of the fields, in their order. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#Config) | Config is what the interface works with. |
| [`Field`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#Field) | Field is a field of the form that starts a fleet. |
| [`Model`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#Model) | Model is the Bubble Tea model. |
| [`NewModel`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#NewModel) | NewModel returns a model that calls the server until ctx ends. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui).
This package is part of [`virtual-evse`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Model]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#Model
