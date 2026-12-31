# carsim

```go
import "github.com/evcorehq/virtual-evse/carsim"
```

Package carsim builds the commands of the simulated car in EVerest.

EVerest's EvManager module plays the car. It reads a list of commands, separated
by ";", on two MQTT topics per connector (docs/upstream.md):

- execute_charging_session starts a new list. EvManager refuses it unless the
  car is unplugged or plugged in without charging (control pilot state A or B).
- modify_charging_session replaces the running list at once.

This package is the only place that knows the command strings (ADR 0006). A
change upstream touches this package and docs/upstream.md, nothing else. The
station package sends the [Command] values over MQTT; this package does no I/O.

## Example

```go
const connectorID = 1

cmd := carsim.Pause(connectorID)

fmt.Println(cmd.Topic)
fmt.Println(cmd.Payload)
```

Output:

```text
everest_external/nodered/1/carsim/cmd/modify_charging_session
pause;sleep 36000
```

## Reference

| Name | What it is |
| --- | --- |
| [`Command`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#Command) | Command is one message to the simulated car. |
| [`Fault`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#Fault) | Fault makes the car leak 30 mA to earth while it stays plugged in. |
| [`Pause`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#Pause) | Pause stops the car drawing power while it stays plugged in (control pilot back to state B). |
| [`PauseDC`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#PauseDC) | PauseDC is Pause for a car at a DC charger. |
| [`PlugIn`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#PlugIn) | PlugIn connects the car to the connector. |
| [`PlugInDC`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#PlugInDC) | PlugInDC connects the car to a connector of a DC charger. |
| [`ResumeDC`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#ResumeDC) | ResumeDC makes a car that PauseDC paused charge again. |
| [`SetDemand`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#SetDemand) | SetDemand changes the power the plugged-in car draws. |
| [`Unplug`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#Unplug) | Unplug disconnects the car. |
| [`UnplugDC`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#UnplugDC) | UnplugDC ends the charge of a car at a DC charger, and disconnects it. |
| [`Demand`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#Demand) | Demand is the power the car asks for in basic AC charging (IEC 61851). |
| [`SinglePhase`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#SinglePhase) | Phase counts the car can draw on. |
| [`ThreePhases`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#ThreePhases) | Phase counts the car can draw on. |
| [`ErrInvalidDemand`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#ErrInvalidDemand) | ErrInvalidDemand is the error that Demand.Validate wraps. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Command]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/carsim#Command
