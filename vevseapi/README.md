# vevseapi

```go
import "github.com/evcorehq/virtual-evse/vevseapi"
```

Package vevseapi is the Go code that buf generates from the protos in
proto/vevse/v1: the messages, and the gRPC clients and servers of the station
API (station.proto, ADR 0008) and of the fleet API (fleet.proto, ADR 0015). The
.proto files are the contract; read them for the meaning of each call and field.

A client connects with google.golang.org/grpc and calls
[NewStationServiceClient] or [NewFleetServiceClient]. The server package
implements [StationServiceServer] and [FleetServiceServer].

## Example

Drive one charging session on station cp001 of a "vevse serve" that runs on this
host: plug in, show a card, wait until the car charges, and unplug. The CSMS of
the station has to accept the card.

```go
package main

import (
    "context"
    "fmt"
    "time"

    "github.com/evcorehq/virtual-evse/vevseapi"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
)

const (
    station = "cp001"
    // evse is the EVSE that the car uses.
    evse = 1
)

// Drive one charging session on station cp001 of a "vevse serve" that runs on
// this host: plug in, show a card, wait until the car charges, and unplug. The
// CSMS of the station has to accept the card.
func main() {
    conn, err := grpc.NewClient("127.0.0.1:50051",
        grpc.WithTransportCredentials(insecure.NewCredentials()))
    if err != nil {
        fmt.Println(err)

        return
    }

    defer func() { _ = conn.Close() }()

    ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
    defer cancel()

    err = charge(ctx, vevseapi.NewStationServiceClient(conn))
    if err != nil {
        fmt.Println(err)
    }
}

func charge(ctx context.Context, stations vevseapi.StationServiceClient) error {
    events, err := stations.WatchEvents(ctx, &vevseapi.WatchEventsRequest{
        StationId: station,
    })
    if err != nil {
        return fmt.Errorf("watch events: %w", err)
    }

    // The server sends the header once it watches, so no event is lost.
    _, err = events.Header()
    if err != nil {
        return fmt.Errorf("wait for the server: %w", err)
    }

    _, err = stations.PlugIn(ctx, &vevseapi.PlugInRequest{
        StationId: station, Evse: evse,
    })
    if err != nil {
        return fmt.Errorf("plug in: %w", err)
    }

    _, err = stations.PresentToken(ctx, &vevseapi.PresentTokenRequest{
        StationId: station, Evse: evse,
        Token: &vevseapi.Token{Value: "AABBCCDD", Type: "ISO14443"},
    })
    if err != nil {
        return fmt.Errorf("show the card: %w", err)
    }

    var event *vevseapi.WatchEventsResponse

    for event.GetName() != "ChargingStarted" {
        event, err = events.Recv()
        if err != nil {
            return fmt.Errorf("wait for the car: %w", err)
        }
    }

    _, err = stations.Unplug(ctx, &vevseapi.UnplugRequest{
        StationId: station, Evse: evse,
    })
    if err != nil {
        return fmt.Errorf("unplug: %w", err)
    }

    return nil
}
```

## Reference

| Name | What it is |
| --- | --- |
| [`FleetServiceClient`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#FleetServiceClient) | FleetServiceClient is the client API for FleetService service. |
| [`FleetServiceServer`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#FleetServiceServer) | FleetServiceServer is the server API for FleetService service. |
| [`StationServiceClient`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#StationServiceClient) | StationServiceClient is the client API for StationService service. |
| [`StationServiceServer`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#StationServiceServer) | StationServiceServer is the server API for StationService service. |
| [`UnsafeFleetServiceServer`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#UnsafeFleetServiceServer) | UnsafeFleetServiceServer may be embedded to opt out of forward compatibility for this service. |
| [`UnsafeStationServiceServer`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#UnsafeStationServiceServer) | UnsafeStationServiceServer may be embedded to opt out of forward compatibility for this service. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[FleetServiceServer]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#FleetServiceServer
[NewFleetServiceClient]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#NewFleetServiceClient
[NewStationServiceClient]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#NewStationServiceClient
[StationServiceServer]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi#StationServiceServer
