# container

```go
import "github.com/evcorehq/virtual-evse/container"
```

Package container runs each charging station in a container of its own (ADR
0015).

A [Station] starts one container from the virtual-evse image. The image runs
"vevse serve", so the station is driven over the same gRPC API that Octane and
the CLI use (proto/vevse/v1/station.proto). Nothing in the image knows that it
is part of a fleet.

The API of a container is published on a free port of 127.0.0.1. The station
folder on this host is mounted into the container, so the OCPP log and the
databases of EVerest stay when the container is gone.

Containers carry the label [LabelDataDir]. [Sweep] uses it to remove what a
server that crashed left behind.

## Example

Remove the containers that a server left behind. A program passes
[container.Exec] as the Runner. This one prints each docker command.

```go
run := func(
    _ context.Context, name string, args ...string,
) (string, error) {
    fmt.Println(name, strings.Join(args, " "))

    return "0123abcd\n", nil
}

err := container.Sweep(context.Background(), run, "/var/lib/vevse")
if err != nil {
    fmt.Println(err)

    return
}
```

Output:

```text
docker ps --all --quiet --filter label=dev.evcore.vevse.data-dir=/var/lib/vevse
docker rm --force 0123abcd
```

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `Profile` | `profile.Profile` | Profile is the station profile. It must be valid, and its CSMS URL must be reachable from a container. |
| `Demand` | `carsim.Demand` | Demand is the power a newly plugged-in car draws. |
| `DataDir` | `string` | DataDir is the absolute data folder of the server. The station keeps its files in DataDir/Folder/\<station id>. |
| `Folder` | `string` | Folder is a folder inside DataDir, or empty. |
| `Image` | `string` | Image is the virtual-evse image. |
| `User` | `string` | User is the "uid:gid" that runs in the container and owns the files. Empty means the user of the image, root. |
| `Run` | `Runner` | Run runs the docker CLI. Use [Exec]. |
| `Dial` | `DialFunc` | Dial connects to the container. Use [Dial]. |
| `Relay` | `bool` | Relay lets NetworkDown cut the connection to the CSMS, as in [station.Config]. |

## Reference

| Name | What it is |
| --- | --- |
| [`Dial`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#Dial) | Dial is the DialFunc for a container on this host. |
| [`Exec`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#Exec) | Exec is the Runner that runs the command on this host. |
| [`ReadMachine`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#ReadMachine) | ReadMachine returns a function that reads the load of the machine that runs the containers. |
| [`Sweep`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#Sweep) | Sweep removes the containers that a server with the same data folder left behind, for example after a crash. |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#Config) | Config is what a station in a container needs. |
| [`DialFunc`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#DialFunc) | DialFunc connects to the API of a container at address (host:port). |
| [`Runner`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#Runner) | Runner runs a command and returns what it prints. |
| [`Station`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#Station) | Station is one charging station in its own container. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#New) | New checks the config and returns a stopped station. |
| [`LabelDataDir`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#LabelDataDir) | LabelDataDir holds the data folder of the server that owns the container. |
| [`LabelStation`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#LabelStation) | LabelStation holds the station identity. |
| [`HostName`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#HostName) | HostName is the name of this host inside a container. |
| [`ErrDocker`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#ErrDocker) | ErrDocker is the error that a failed docker command wraps. |
| [`ErrLoopbackCSMS`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#ErrLoopbackCSMS) | ErrLoopbackCSMS is the error New wraps when the CSMS URL names this host as localhost: inside the container that is the container itself. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/container).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Dial]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#Dial
[Exec]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#Exec
[LabelDataDir]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#LabelDataDir
[Station]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#Station
[Sweep]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#Sweep
[container.Exec]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/container#Exec
[station.Config]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Config
