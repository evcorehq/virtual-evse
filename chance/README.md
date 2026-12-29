# chance

```go
import "github.com/evcorehq/virtual-evse/chance"
```

Package chance draws the random events of a fleet (ADR 0015).

A [Table] gives each event a percentage: its chance per charging session.
[Table.Draw] returns the events of one session. The draw depends only on the
seed, the station and the session, so the same seed gives the same events,
whatever the timing of the run. The odds of one event do not change the draws of
another.

A table is a text with one event per line:

```text
5%   unplug-early
2.5% car-fault  # comments work as in a script
```

The package only draws. The package fleet makes the events happen.

## Example

The same seed, station and session always give the same events.

```go
table, err := chance.Parse(strings.NewReader(`
    30%  wrong-card
    100% car-pause
    50%  unplug-early
`))
if err != nil {
    fmt.Println(err)

    return
}

const (
    seed     = 7
    station  = 1
    first    = 1
    sessions = 3
    percent  = 100
)

for session := first; session <= sessions; session++ {
    fmt.Printf("session %d:", session)

    for _, event := range table.Draw(seed, station, session) {
        fmt.Printf(" %s at %.0f%%", event.Kind, event.At*percent)
    }

    fmt.Println()
}
```

Output:

```text
session 1: car-pause at 83%
session 2: car-pause at 66% unplug-early at 75%
session 3: wrong-card at 0% car-pause at 24% unplug-early at 64%
```

## Reference

| Name | What it is |
| --- | --- |
| [`Pick`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#Pick) | Pick returns a number from 0 to choices-1 for a station: each is as likely as the others. |
| [`Event`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#Event) | Event is an event of one session. |
| [`Kind`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#Kind) | Kind is a random event. |
| [`Kinds`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#Kinds) | Kinds returns every event, in the order of the draws. |
| [`WrongCard`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#WrongCard) | WrongCard shows an unknown card first, and the right one after it. |
| [`UnplugEarly`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#UnplugEarly) | UnplugEarly takes the car away before the end of the script. |
| [`CarPause`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#CarPause) | CarPause stops the charge for a while. |
| [`NetworkLoss`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#NetworkLoss) | NetworkLoss cuts the connection to the CSMS for a while. |
| [`CarFault`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#CarFault) | CarFault makes the car leak current to earth, and leave. |
| [`Reboot`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#Reboot) | Reboot cuts the power of the station. |
| [`Table`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#Table) | Table holds the chance of each event per charging session, in percent. |
| [`Parse`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#Parse) | Parse reads a table. |
| [`ErrInvalid`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#ErrInvalid) | ErrInvalid is the error that every wrong table wraps. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Table.Draw]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#Table.Draw
[Table]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/chance#Table
