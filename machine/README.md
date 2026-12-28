# machine

```go
import "github.com/evcorehq/virtual-evse/machine"
```

Package machine reads how busy the machine is that runs the stations, and says
how many more stations it can take (ADR 0016).

The machine is the one that runs the containers. With Docker Desktop that is its
virtual machine, not the laptop around it. [Meter] therefore reads the text of
/proc/stat and /proc/meminfo with a function of the caller.

## Example

A laptop with 4 CPUs, a fourth of them busy, and 8 GB of free memory.

```go
const (
    cpus     = 4
    aFourth  = 0.25
    gigabyte = 1 << 30
    memory   = 16 * gigabyte
    free     = 8 * gigabyte
)

load := machine.Load{
    CPUs: cpus, CPU: aFourth, Memory: memory, Free: free,
}

fmt.Println(load.Safe(), "stations")
fmt.Println("busy:", load.IsBusy())
```

Output:

```text
60 stations
busy: false
```

## Reference

| Name | What it is |
| --- | --- |
| [`Load`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/machine#Load) | Load is how busy a machine is. |
| [`Meter`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/machine#Meter) | Meter measures the load. |
| [`NewMeter`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/machine#NewMeter) | NewMeter returns a meter that reads with read. |
| [`ReadFunc`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/machine#ReadFunc) | ReadFunc returns the text of /proc/stat and /proc/meminfo, in any order. |
| [`StationMemory`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/machine#StationMemory) | StationMemory is the memory of one station, in bytes. |
| [`StationsPerCPU`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/machine#StationsPerCPU) | StationsPerCPU is the number of stations that keep one CPU busy for about 60 percent. |
| [`ErrUnreadable`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/machine#ErrUnreadable) | ErrUnreadable is the error that Meter.Load wraps when the text is not that of /proc/stat and /proc/meminfo. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/machine).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Meter]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/machine#Meter
