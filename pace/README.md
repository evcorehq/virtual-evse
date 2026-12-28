# pace

```go
import "github.com/evcorehq/virtual-evse/pace"
```

Package pace is a clock for waits that a speed shortens, from 1x to 10x (ADR
0015). It scales the waits of a script only: EVerest and the CSMS keep real
time.

At speed 10, a wait of 9 minutes takes 54 seconds. The speed can change while a
script runs, and a [Clock] can serve many stations at once.

## Example

At speed 10 a wait of 100 ms takes 10 ms.

```go
const speed = 10

clock, err := pace.New(speed)
if err != nil {
    fmt.Println(err)

    return
}

err = clock.Wait(context.Background(), time.Second/speed)
fmt.Println(clock.Speed(), err)
```

Output:

```text
10 <nil>
```

## Reference

| Name | What it is |
| --- | --- |
| [`Clock`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/pace#Clock) | Clock runs waits at a speed that can change while they run. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/pace#New) | New returns a clock that runs at speed times real time. |
| [`MinSpeed`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/pace#MinSpeed) | The range of a speed. |
| [`MaxSpeed`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/pace#MaxSpeed) | The range of a speed. |
| [`ErrInvalidSpeed`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/pace#ErrInvalidSpeed) | ErrInvalidSpeed is the error that New and Clock.SetSpeed wrap for a speed outside MinSpeed to MaxSpeed. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/pace).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Clock]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/pace#Clock
