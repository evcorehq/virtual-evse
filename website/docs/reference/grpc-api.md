---
title: The gRPC API
description: Drive stations and fleets from your own program.
sidebar_position: 6
---

`vevse serve` listens on `127.0.0.1:50051`. The commands and the terminal
interface are clients of this API, so your program can do all that they do.

The contract is in
[`proto/vevse/v1`](https://github.com/evcorehq/virtual-evse/tree/main/proto/vevse/v1).
Go programs can import
[`vevseapi`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/vevseapi). For
other languages, generate a client from the two files.

## One session in Go

```go
package main

import (
    "context"
    "log"

    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"

    "github.com/evcorehq/virtual-evse/vevseapi"
)

func main() {
    conn, err := grpc.NewClient("127.0.0.1:50051",
        grpc.WithTransportCredentials(insecure.NewCredentials()))
    if err != nil {
        log.Fatal(err)
    }
    defer conn.Close()

    ctx := context.Background()
    stations := vevseapi.NewStationServiceClient(conn)

    // The station cp001 runs already: vevse station start.
    _, err = stations.PlugIn(ctx, &vevseapi.PlugInRequest{
        StationId: "cp001", Evse: 1,
    })
    if err != nil {
        log.Fatal(err)
    }

    _, err = stations.PresentToken(ctx, &vevseapi.PresentTokenRequest{
        StationId: "cp001", Evse: 1,
        Token: &vevseapi.Token{Value: "AABBCCDD", Type: "ISO14443"},
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

## StationService

| Call | What it does |
| --- | --- |
| `GetVersion` | Returns the version of the API: `v1` |
| `StartStation` | Turns a station on, and returns when every EVSE is up |
| `StopStation` | Turns it off. Its folder stays |
| `PlugIn`, `Unplug` | The car connects or leaves |
| `SetDemand` | Changes the power that the car draws |
| `Pause`, `Resume` | The car stops or goes on charging |
| `PresentToken` | The driver shows a card |
| `CarFault` | The car leaks current to earth |
| `RebootStation` | Cuts the power, and boots again |
| `NetworkDown`, `NetworkUp` | Cuts the connection, and brings it back. The station needs `relay` |
| `WatchEvents` | A stream of the session events from now on |
| `WatchMessages` | A stream of the OCPP messages since the start of the station |

## FleetService

A server runs one fleet at a time. The calls of `StationService` work on its
stations too.

| Call | What it does |
| --- | --- |
| `StartFleet` | Checks the plan and returns. The stations start one after the other |
| `GetFleet` | Returns every station, the answers of the CSMS and the last events |
| `GetMachine` | Returns the load of the machine and the safe number of stations |
| `DoAction` | Does one action on some stations, or on all |
| `SetFleetSpeed` | Changes the speed |
| `StopFleet` | Stops the stations, and returns the last state |

## Errors

| Code | Meaning |
| --- | --- |
| `INVALID_ARGUMENT` | A wrong profile, EVSE, card, action or plan |
| `NOT_FOUND` | No such station, or no fleet |
| `ALREADY_EXISTS` | The station or a fleet runs already |
| `FAILED_PRECONDITION` | The station is not ready or has no relay, or the machine is too small |
| `DEADLINE_EXCEEDED` | EVerest did not start, or a station did not stop, in time |
| `ABORTED` | The station was stopped while it started |

## Security

The API has no TLS and no login, and it holds the passwords of the stations.
Leave it on `127.0.0.1`. To reach it from another machine, use an SSH tunnel:

```bash
ssh -N -L 50051:127.0.0.1:50051 my-test-machine
```
