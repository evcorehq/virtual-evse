# fleet

```go
import "github.com/evcorehq/virtual-evse/fleet"
```

Package fleet runs a group of up to 100 charging stations that share a profile
and a script (ADR 0015).

A [Plan] says how many stations there are and what they do. [New] checks it, and
[Fleet.Run] starts the stations one after the other and runs the script on each,
once per charging session. Meanwhile [Fleet.Status] returns a snapshot,
[Fleet.Do] does an action by hand, and [Fleet.SetSpeed] changes the speed of the
waits.

The package reads the OCPP 1.6 messages of the stations to count the sessions: a
session is completed when the CSMS accepted StartTransaction and answered
StopTransaction. It sends no message and holds no verdict on OCPP rules.

## Example

The CSMS must know the stations and cards of a fleet before it starts.

```go
const (
    count = 100
    first = 0
    last  = count - 1
)

identities := fleet.Identities("cp", count)

fmt.Println(identities[first].StationID, identities[first].Card)
fmt.Println(identities[last].StationID, identities[last].Card)
```

Output:

```text
cp001 EC000001
cp100 EC000064
```

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `Plan` | `Plan` |  |
| `Launch` | `func(ctx context.Context, prof profile.Profile) (Station, error)` | Launch builds a station and starts it. The caller stops it, after [Fleet.Run] has returned. |
| `Machine` | `func(ctx context.Context) (machine.Load, error)` | Machine returns the load of the machine that runs the stations, and Stop stops a station when that machine stays too busy. Without Machine the fleet has no guard. |
| `Stop` | `func(ctx context.Context, stationID string)` |  |

## Reference

| Name | What it is |
| --- | --- |
| [`Answers`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Answers) | Answers says how the CSMS answered one kind of request. |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Config) | Config is what a fleet needs. |
| [`Entry`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Entry) | Entry is one thing that happened in a fleet. |
| [`Fleet`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Fleet) | Fleet is a group of stations. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#New) | New checks the plan and returns a fleet that has not started. |
| [`Identity`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Identity) | Identity is what a CSMS must know to accept a station. |
| [`Identities`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Identities) | Identities returns the identities of a fleet of count stations, whose station identities start with prefix. |
| [`Plan`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Plan) | Plan says what a fleet is and does. |
| [`State`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#State) | State is what a station of a fleet does. |
| [`Waiting`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Waiting) | Waiting stations have not started yet. |
| [`Starting`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Starting) | Starting stations boot. |
| [`Idle`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Idle) | Idle stations are up and have no script. |
| [`Charging`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Charging) | Charging stations run a session, from the first line of the script on. |
| [`Done`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Done) | Done stations have run all their sessions. |
| [`Failed`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Failed) | Failed stations did not start, or stopped. |
| [`Stopped`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Stopped) | Stopped stations were stopped, or never started, since the machine was too busy. |
| [`Station`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Station) | Station is what a fleet drives. |
| [`StationStatus`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#StationStatus) | StationStatus is the state of one station. |
| [`Status`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Status) | Status is a snapshot of a fleet. |
| [`MaxCount`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#MaxCount) | MaxCount is the largest number of stations in a fleet. |
| [`MeterInterval`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#MeterInterval) | MeterInterval is the time between two meter values when the profile of the plan has none. |
| [`ErrNoStation`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#ErrNoStation) | ErrNoStation is the error that Fleet.Do wraps when the fleet has no station with that identity. |
| [`ErrNotUp`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#ErrNotUp) | ErrNotUp is the error that Fleet.Do wraps when the station has not started yet, or has failed. |
| [`ErrInvalidAction`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#ErrInvalidAction) | ErrInvalidAction is the error that Fleet.Do wraps for an action that only a script can do. |
| [`ErrInvalidPlan`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#ErrInvalidPlan) | ErrInvalidPlan is the error that every wrong plan wraps. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Fleet.Do]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Fleet.Do
[Fleet.Run]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Fleet.Run
[Fleet.SetSpeed]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Fleet.SetSpeed
[Fleet.Status]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Fleet.Status
[New]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#New
[Plan]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Plan
