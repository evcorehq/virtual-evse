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
| `Version` | `string` | Version is the version of this program. |
| `Fleet` | `Form[*vevseapi.StartFleetRequest]` | Fleet is the form that starts a fleet, and Station the one that starts a single station. |
| `Station` | `Form[*vevseapi.StartStationRequest]` |  |
| `Script` | `Form[Run]` | Script is the form that runs a script on a station. Its field for the EVSE has the label [EVSELabel]. |
| `Cards` | `Form[[]string]` | Cards is the form that lists the stations and cards of a fleet, one per line. |
| `CA` | `Form[[]string]` | CA is the form that writes a test CA. Its result names the files. |
| `Status` | `func(*vevseapi.Fleet) string` | Status returns the state of a fleet as text, and Summary that of a fleet that stopped. |
| `Summary` | `func(*vevseapi.Fleet) string` | Status returns the state of a fleet as text, and Summary that of a fleet that stopped. |
| `Named` | `[]NamedCard` | Named are the cards that the list of actions offers by name. |

## Reference

| Name | What it is |
| --- | --- |
| [`Keys`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#Keys) | Keys returns the keys that do something with a station or the fleet, as the menu shows them, with what they do. |
| [`Choice`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#Choice) | Choice is a value of a field that the user selects. |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#Config) | Config is what the interface works with. |
| [`Field`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#Field) | Field is a field of a form. |
| [`Form`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#Form) | Form is a form that asks for what a command needs. |
| [`Model`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#Model) | Model is the Bubble Tea model. |
| [`NewModel`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#NewModel) | NewModel returns a model that calls the server until ctx ends. |
| [`NamedCard`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#NamedCard) | NamedCard is a card that the CSMS knows in some way, such as an expired one. |
| [`Run`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#Run) | Run is a script to run on a station. |
| [`EVSELabel`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#EVSELabel) | EVSELabel is the label of the field for the EVSE in the form of a script. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui).
This package is part of [`virtual-evse`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[EVSELabel]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#EVSELabel
[Model]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/tui#Model
