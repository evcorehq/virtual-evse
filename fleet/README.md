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

The stations can speak different OCPP versions (ADR 0017): with Plan.Versions,
the stations take them in sequence, or at random. [Plan.Identities] says which
station gets which version. A random draw depends only on the seed of the plan.

With Plan.Cars in place of the script, each session draws one of several cars,
with a script of its own (ADR 0019). [Status] counts the sessions of each car.

With security profile 3 each station has a client certificate of its own, which
the [StationCA] of the plan issues (ADR 0023). With an [Enrolment] the CSMS
signs it over OCPP, and an [Operator] asks the CSMS to do so (ADR 0026).

The package reads the OCPP messages of the stations to count the sessions: a
session is completed when the CSMS accepted the start of its transaction and
answered the end. That is StartTransaction and StopTransaction in OCPP 1.6, and
TransactionEvent in OCPP 2.0.1 and 2.1. The package sends no message and holds
no verdict on OCPP rules.

## Example

Each station of a fleet gets a certificate of its own.

```go
package main

import (
    "crypto/ecdsa"
    "crypto/elliptic"
    "crypto/rand"
    "crypto/tls"
    "crypto/x509"
    "crypto/x509/pkix"
    "encoding/pem"
    "fmt"
    "time"

    "github.com/evcorehq/virtual-evse/fleet"
    "github.com/evcorehq/virtual-evse/profile"
)

// makeCA returns the certificate of a CA and its key, as their files hold them.
//

func makeCA() (string, string) {

    template := &x509.Certificate{

        Subject:  pkix.Name{Organization: []string{"Example Charging"}},
        NotAfter: time.Now().Add(time.Hour),
        IsCA:     true, BasicConstraintsValid: true,
    }

    signer, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
    if err != nil {
        return "", ""
    }

    signed, err := x509.CreateCertificate(rand.Reader, template, template,
        signer.Public(), signer)
    if err != nil {
        return "", ""
    }

    private, err := x509.MarshalPKCS8PrivateKey(signer)
    if err != nil {
        return "", ""
    }

    return string(pem.EncodeToMemory(&pem.Block{
            Type: "CERTIFICATE", Headers: nil, Bytes: signed,
        })), string(pem.EncodeToMemory(&pem.Block{
            Type: "PRIVATE KEY", Headers: nil, Bytes: private,
        }))
}

// Each station of a fleet gets a certificate of its own.
func main() {
    authority, err := fleet.ParseStationCA(makeCA())
    if err != nil {
        fmt.Println(err)

        return
    }


    plan := fleet.Plan{StationCA: authority}


    prof, err := plan.WithCertificate(profile.Profile{StationID: "cp001"})
    if err != nil {
        fmt.Println(err)

        return
    }

    pair, err := tls.X509KeyPair([]byte(prof.Certificate),
        []byte(prof.CertificateKey))
    if err != nil {
        fmt.Println(err)

        return
    }

    fmt.Println(pair.Leaf.Subject)
}
```

Output:

```text
CN=cp001,O=Example Charging
```

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `Plan` | `Plan` |  |
| `Launch` | `func(ctx context.Context, prof profile.Profile) (Station, error)` | Launch builds a station and starts it. The caller stops it, after [Fleet.Run] has returned. |
| `Operator` | `Operator` | Operator enrols the stations. Plan.Enrolment needs it. |
| `Machine` | `func(ctx context.Context) (machine.Load, error)` | Machine returns the load of the machine that runs the stations, and Stop stops a station when that machine stays too busy. Without Machine the fleet has no guard. |
| `Stop` | `func(ctx context.Context, stationID string)` |  |

## Reference

| Name | What it is |
| --- | --- |
| [`Answers`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Answers) | Answers says how the CSMS answered one kind of request of the stations that speak one OCPP version. |
| [`Car`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Car) | Car is a kind of car that comes to charge, with its driver. |
| [`CarStatus`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#CarStatus) | CarStatus counts the sessions of one car. |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Config) | Config is what a fleet needs. |
| [`Enrolment`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Enrolment) | Enrolment lets the CSMS sign the certificate of each station, in place of a StationCA (ADR 0026). |
| [`Entry`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Entry) | Entry is one thing that happened in a fleet. |
| [`Fleet`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Fleet) | Fleet is a group of stations. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#New) | New checks the plan and returns a fleet that has not started. |
| [`Identity`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Identity) | Identity is what a CSMS must know to accept a station. |
| [`Operator`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Operator) | Operator does what the operator of a CSMS does by hand. |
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
| [`StationCA`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#StationCA) | StationCA is a certificate authority that issues the client certificates of a fleet, one for each station (OCPP 2.0.1 and 2.1 Part 2, A00.FR.427). |
| [`ParseStationCA`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#ParseStationCA) | ParseStationCA reads a CA from its certificate and its private key, both as PEM. |
| [`StationStatus`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#StationStatus) | StationStatus is the state of one station. |
| [`Status`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Status) | Status is a snapshot of a fleet. |
| [`MaxCount`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#MaxCount) | MaxCount is the largest number of stations in a fleet. |
| [`MeterInterval`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#MeterInterval) | MeterInterval is the time between two meter values when the profile of the plan has none. |
| [`ErrNoStation`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#ErrNoStation) | ErrNoStation is the error that Fleet.Do wraps when the fleet has no station with that identity. |
| [`ErrNotUp`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#ErrNotUp) | ErrNotUp is the error that Fleet.Do wraps when the station has not started yet, or has failed. |
| [`ErrInvalidAction`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#ErrInvalidAction) | ErrInvalidAction is the error that Fleet.Do wraps for an action that only a script can do. |
| [`ErrInvalidCA`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#ErrInvalidCA) | ErrInvalidCA is the error that every wrong station CA wraps. |
| [`ErrInvalidPlan`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#ErrInvalidPlan) | ErrInvalidPlan is the error that every wrong plan wraps. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Enrolment]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Enrolment
[Fleet.Do]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Fleet.Do
[Fleet.Run]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Fleet.Run
[Fleet.SetSpeed]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Fleet.SetSpeed
[Fleet.Status]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Fleet.Status
[New]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#New
[Operator]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Operator
[Plan.Identities]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Plan.Identities
[Plan]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Plan
[StationCA]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#StationCA
[Status]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/fleet#Status
