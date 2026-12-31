# profile

```go
import "github.com/evcorehq/virtual-evse/profile"
```

Package profile describes one virtual charging station: its OCPP version, its
identity, the CSMS it connects to, its security profile and its EVSEs.

A [Profile] is the input of the config renderer
(github.com/evcorehq/virtual-evse/render). [Profile.Validate] checks it before
anything starts, so a wrong profile fails early with an error that names the
field.

## Example

A station with one AC EVSE that speaks OCPP 2.0.1 with Basic authentication over
plain WebSocket (security profile 1).

```go
const noMeterValues = 0

const (
    maxCurrentA = 32
    oneEVSE     = 1
    notDC       = 0
)

station := profile.Profile{
    OCPPVersion:       profile.OCPP201,
    StationID:         "cp-example",
    CSMSURL:           "ws://localhost:8081/",
    SecurityProfile:   profile.SecurityProfileBasic,
    BasicAuthPassword: "0123456789abcdef",
    EVSEs:             oneEVSE,
    ConnectorType:     "cType2",
    MaxCurrentA:       maxCurrentA,
    Phases:            profile.ThreePhases,
    DCPowerW:          notDC,
    DCVoltageV:        notDC,
    Vendor:            "evcore",
    Model:             "virtual-evse",
    FirmwareVersion:   "0.1",
    MeterInterval:     noMeterValues,
    CSMSRootCA:        "",
    Certificate:       "",
    CertificateKey:    "",
    OrganizationName:  "",
    CountryName:       "",
}

fmt.Println(station.Validate())

station.CSMSURL = "wss://localhost:8443/"
fmt.Println(station.Validate())
```

Output:

```text
<nil>
invalid station profile: CSMSURL: security profile 1 needs ws, not "wss"
```

## Reference

| Name | What it is |
| --- | --- |
| [`Profile`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#Profile) | Profile is one virtual charging station. |
| [`Version`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#Version) | Version is the OCPP version a station speaks. |
| [`OCPP16`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#OCPP16) | The OCPP versions virtual-evse supports (ADR 0011). |
| [`OCPP201`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#OCPP201) | The OCPP versions virtual-evse supports (ADR 0011). |
| [`OCPP21`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#OCPP21) | The OCPP versions virtual-evse supports (ADR 0011). |
| [`SecurityProfileNone`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#SecurityProfileNone) | Security profiles. |
| [`SecurityProfileBasic`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#SecurityProfileBasic) | Security profiles. |
| [`SecurityProfileTLS`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#SecurityProfileTLS) | Security profiles. |
| [`SecurityProfileMTLS`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#SecurityProfileMTLS) | Security profiles. |
| [`SinglePhase`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#SinglePhase) | The phases of an EVSE. |
| [`ThreePhases`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#ThreePhases) | The phases of an EVSE. |
| [`NominalVoltage`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#NominalVoltage) | NominalVoltage is the voltage between a phase and the neutral of the simulated grid, in volt (EVerest's YetiSimulator). |
| [`ErrInvalidProfile`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#ErrInvalidProfile) | ErrInvalidProfile is the error every validation failure wraps. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Profile.Validate]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#Profile.Validate
[Profile]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/profile#Profile
