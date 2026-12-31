# backend

```go
import "github.com/evcorehq/virtual-evse/backend"
```

Package backend starts and stops the EVerest stack of a station.

[Runtime] is the interface that runs one station (ADR 0005). [Process]
implements it: it runs the MQTT broker and the EVerest manager as child
processes, on Linux with EVerest installed and inside the image. It runs one
station at a time, on the broker at [BrokerAddress]. The container package runs
each station in a container of its own.

## Reference

| Name | What it is |
| --- | --- |
| [`Process`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#Process) | Process is the process backend: the MQTT broker and the EVerest manager run as child processes of this program, with the station folder as the working directory (ADR 0005). |
| [`Runtime`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#Runtime) | Runtime starts and stops stations. |
| [`Station`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#Station) | Station is what a backend needs to run one station. |
| [`DefaultPrefix`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#DefaultPrefix) | DefaultPrefix is where the virtual-evse image installs EVerest. |
| [`BrokerAddress`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#BrokerAddress) | BrokerAddress is the MQTT broker that the process backend starts, and the EVerest default broker. |
| [`ManagerLog`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#ManagerLog) | ManagerLog and BrokerLog are the log files the process backend writes in the station folder. |
| [`BrokerLog`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#BrokerLog) | Defaults of the process backend. |
| [`DefaultBroker`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#DefaultBroker) | DefaultBroker is the broker program of the virtual-evse image. |
| [`ErrBrokerInUse`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#ErrBrokerInUse) | ErrBrokerInUse is the error Process.Start wraps when another program already serves BrokerAddress, or when the started broker exits. |
| [`ErrInvalidStation`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#ErrInvalidStation) | ErrInvalidStation is the error that Process.Start wraps when the station misses a required field. |
| [`ErrNoLink`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#ErrNoLink) | ErrNoLink is the error Process.Start wraps when it cannot make the network link between a DC charger and its car. |
| [`ErrNoStation`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#ErrNoStation) | ErrNoStation is the error Process.Stop wraps for an unknown name. |
| [`ErrProxyName`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#ErrProxyName) | ErrProxyName is the error Process.Start wraps when this host cannot look up the proxy in Station Env, the relay of a station. |
| [`ErrStationExists`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#ErrStationExists) | ErrStationExists is the error Process.Start wraps when a station runs already: the process backend runs one station at a time. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[BrokerAddress]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#BrokerAddress
[Process]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#Process
[Runtime]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/backend#Runtime
