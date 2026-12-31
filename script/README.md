# script

```go
import "github.com/evcorehq/virtual-evse/script"
```

Package script reads and runs the scripts of vevse run (ADR 0013, ADR 0015):
what a driver and a car do at one charging station, one action per line.

```text
# A comment. Empty lines are fine.
plug-in
wait 30s
token
wait-for ChargingStarted 60s
wait 9m
unplug
```

The actions:

```text
plug-in            the car connects
unplug             the car leaves
token [ID [TYPE]]  the driver shows the card ID, or the station's own
demand AMPERE PHASES  the car draws this current on 1 or 3 phases
pause, resume      the car stops or goes on charging, still plugged in
car-fault          the car leaks current to earth, until it leaves
fault NAME         the station gets a fault, such as emergency-stop
clear-fault [NAME]  this fault ends, or every one
network-down       the station loses its connection to the CSMS
network-degrade PROBLEM...  the connection gets bad: delay=2s, rate=500
                   (bytes per second), break-every=30s or silent
network-up         the connection is good again
reboot             the station loses power and boots again
wait DURATION      waits; the speed shortens it
wait-for EVENT DURATION  waits for a session event, at most this long
                   in real time
```

A script speaks of physical events only and holds no verdict on OCPP rules. Test
cases belong in Octane (ADR 0008).

## Example

Read the script of one charging session. An error names the line.
[script.Script.Run] then runs it on a station.

```go
session, err := script.Parse(strings.NewReader(`# a short visit
plug-in
token AABBCCDD
wait-for ChargingStarted 60s
wait 9m
unplug
`))
if err != nil {
    fmt.Println(err)

    return
}

for _, step := range session {
    fmt.Println(step.Line, step)
}

_, err = script.Parse(strings.NewReader("plug-in\nfly away\n"))
fmt.Println(err)
```

Output:

```text
2 plug-in
3 token AABBCCDD
4 wait-for ChargingStarted 1m0s
5 wait 9m0s
6 unplug
line 2: invalid script: unknown action "fly"
```

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `Station` | `Station` | Station is the running station. |
| `EVSE` | `int` | EVSE is the EVSE of every action, from 1. |
| `Card` | `string` | Card is the station's own card, for "token" without an ID. |
| `Clock` | `*pace.Clock` | Clock runs the "wait" steps. |
| `Before` | `func(Step)` | Before is called before each step. |

## Reference

| Name | What it is |
| --- | --- |
| [`Problems`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Problems) | Problems returns the arguments of NetworkDegrade for a bad network. |
| [`Action`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Action) | Action is what one line of a script does. |
| [`PlugIn`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#PlugIn) | The actions, as a script writes them. |
| [`Unplug`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Unplug) | The actions, as a script writes them. |
| [`Token`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Token) | The actions, as a script writes them. |
| [`Demand`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Demand) | The actions, as a script writes them. |
| [`Pause`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Pause) | The actions, as a script writes them. |
| [`Resume`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Resume) | The actions, as a script writes them. |
| [`CarFault`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#CarFault) | The actions, as a script writes them. |
| [`Fault`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Fault) | Fault and ClearFault are for the hardware of the station. |
| [`ClearFault`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#ClearFault) | The actions, as a script writes them. |
| [`Reboot`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Reboot) | The actions, as a script writes them. |
| [`Wait`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Wait) | The actions, as a script writes them. |
| [`WaitFor`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#WaitFor) | The actions, as a script writes them. |
| [`NetworkDown`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#NetworkDown) | NetworkDown, NetworkDegrade and NetworkUp need a station with a relay. |
| [`NetworkDegrade`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#NetworkDegrade) | The actions, as a script writes them. |
| [`NetworkUp`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#NetworkUp) | The actions, as a script writes them. |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Config) | Config says where and how a script runs. |
| [`Script`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Script) | Script is a list of steps that run in order. |
| [`Parse`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Parse) | Parse reads a script. |
| [`Station`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Station) | Station is what a script drives. |
| [`Step`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Step) | Step is one action with its arguments. |
| [`ParseStep`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#ParseStep) | ParseStep reads one action with its arguments, such as "token AABBCCDD". |
| [`ErrNoCard`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#ErrNoCard) | ErrNoCard is the error of \[Run\] for a "token" step without an ID when the station has no card of its own. |
| [`ErrNoEvent`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#ErrNoEvent) | ErrNoEvent is the error that \[Run\] wraps when a "wait-for" event did not come in time. |
| [`ErrEventsEnded`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#ErrEventsEnded) | ErrEventsEnded is the error that \[Run\] wraps when a "wait-for" event cannot come any more, for example because the station stopped. |
| [`ErrInvalid`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#ErrInvalid) | ErrInvalid is the error that Parse and ParseStep wrap. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/script).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[script.Script.Run]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/script#Script.Run
