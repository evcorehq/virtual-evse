# station

```go
import "github.com/evcorehq/virtual-evse/station"
```

Package station is the station API: one virtual charging station, driven in
physical terms.

A [Station] renders the EVerest configuration of its profile into its folder,
starts EVerest through a runtime backend, and then talks to EVerest over MQTT
only (ADR 0002). [Station.Start] returns once every EVSE can take a session: the
EVerest API modules report ready and every EVSE reports [Enabled]. Then:

- [Station.PlugIn], [Station.Unplug], [Station.SetDemand], [Station.Pause],
  [Station.Resume] and [Station.CarFault] drive the simulated car through the
  carsim commands (ADR 0006).
- [Station.PresentToken] shows an RFID card through auth_token_provider_API.
- [Station.Events] streams the session events of every EVSE from
  evse_manager_consumer_API, and [Station.Messages] the OCPP messages from the
  log of EVerest.
- [Station.RaiseFault] and [Station.ClearFault] break the hardware and repair it
  (ADR 0025).
- [Station.NetworkDown], [Station.DegradeNetwork] and [Station.NetworkUp] cut
  the connection to the CSMS, make it bad and bring it back, and
  [Station.Reboot] cuts the power.

The API never sends an OCPP message. EVerest decides which OCPP messages a
physical event causes, as a real charger would.

The station folder keeps the OCPP databases, so a station started again in the
same folder is the same station, with its configuration and queued messages. A
message EVerest has not sent when [Station.Stop] runs stays queued for the next
start, as on a real charger that loses power.

EVSEs are numbered from 1 and have one connector each, with the same number.
Methods return errors and never panic, log or exit.

## Example

Configure an OCPP 1.6 station that runs EVerest on this host. Start, PlugIn,
PresentToken and Unplug then drive one charging session.

```go
const (
    maxCurrentA = 32
    carCurrentA = 16
    oneEVSE     = 1
    notDC       = 0
)

vevse, err := station.New(station.Config{
    Profile: profile.Profile{
        OCPPVersion:       profile.OCPP16,
        StationID:         "cp-example",
        CSMSURL:           "ws://csms.example:8180/",
        SecurityProfile:   profile.SecurityProfileNone,
        BasicAuthPassword: "",
        EVSEs:             oneEVSE,
        ConnectorType:     "cType2",
        MaxCurrentA:       maxCurrentA,
        Phases:            profile.ThreePhases,
        DCPowerW:          notDC,
        DCVoltageV:        notDC,
        Vendor:            "example vendor",
        Model:             "virtual-evse",
        FirmwareVersion:   "0.1",
        MeterInterval:     time.Minute,
        CSMSRootCA:        "",
        Certificate:       "",
        CertificateKey:    "",
        OrganizationName:  "",
        CountryName:       "",
    },
    Dir:        "/var/lib/vevse/cp-example",
    EVerestDir: "",
    Runtime:    &backend.Process{Prefix: "", Broker: ""},
    Dial: station.DialBroker(backend.BrokerAddress,
        "vevse-cp-example"),
    Demand: carsim.Demand{
        CurrentA: carCurrentA,
        Phases:   carsim.ThreePhases,
    },
    Relay: false,
})
if err != nil {
    fmt.Println(err)

    return
}

fmt.Println(vevse.Profile().StationID)
```

Output:

```text
cp-example
```

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `Profile` | `profile.Profile` | Profile is the station profile. It must be valid. |
| `Dir` | `string` | Dir is the absolute station folder on this host. Start creates it and writes the rendered files there; EVerest keeps the station's databases in it. |
| `EVerestDir` | `string` | EVerestDir is the station folder as EVerest sees it: an absolute slash path, since EVerest runs on Linux. Empty means Dir, which is right when EVerest runs on this host (backend.Process). |
| `Runtime` | `backend.Runtime` | Runtime starts and stops EVerest, for example a \*backend.Process. |
| `Dial` | `DialFunc` | Dial connects to the station's MQTT broker. [DialBroker] returns one for a broker address. |
| `Demand` | `carsim.Demand` | Demand is the power a newly plugged-in car draws. |
| `Relay` | `bool` | Relay puts a relay between the station and the CSMS, so that [Station.NetworkDown] can cut the connection. It works with every security profile, and the OCPP settings of the station do not change: EVerest finds the relay in its environment. It needs EVerest on this host. |

## Reference

| Name | What it is |
| --- | --- |
| [`Bus`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Bus) | Bus publishes and subscribes on the EVerest broker. |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Config) | Config is what a station needs. |
| [`DialFunc`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#DialFunc) | DialFunc connects to the station's broker. |
| [`DialBroker`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#DialBroker) | DialBroker returns a DialFunc for the MQTT broker at address (host:port), with clientID as the MQTT client id. |
| [`Event`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Event) | Event is one session event of one EVSE. |
| [`EventName`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#EventName) | EventName is the name of a session event, as EVerest's evse_manager_consumer_API names it (SessionEventEnum). |
| [`Authorized`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Authorized) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`Deauthorized`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Deauthorized) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`Enabled`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Enabled) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`Disabled`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Disabled) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`SessionStarted`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#SessionStarted) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`AuthRequired`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#AuthRequired) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`TransactionStarted`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#TransactionStarted) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`PrepareCharging`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#PrepareCharging) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`ChargingStarted`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ChargingStarted) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`ChargingPausedEV`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ChargingPausedEV) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`ChargingPausedEVSE`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ChargingPausedEVSE) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`StoppingCharging`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#StoppingCharging) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`ChargingFinished`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ChargingFinished) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`TransactionFinished`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#TransactionFinished) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`SessionFinished`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#SessionFinished) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`ReservationStart`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ReservationStart) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`ReservationEnd`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ReservationEnd) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`PluginTimeout`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#PluginTimeout) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`SwitchingPhases`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#SwitchingPhases) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`SessionResumed`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#SessionResumed) | Session events of everest-core 2026.10.0 (docs/upstream.md). |
| [`FaultAt`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#FaultAt) | FaultAt is a fault that an EVSE has. |
| [`Message`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Message) | Message is one OCPP-J message of the station. |
| [`Network`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Network) | Network describes a bad network. |
| [`NetworkState`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#NetworkState) | NetworkState is the network of a station now. |
| [`Station`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station) | Station is one virtual charging station. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#New) | New checks the config and returns a stopped station. |
| [`Token`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Token) | Token is an identification token, such as an RFID card. |
| [`TokenCentral`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#TokenCentral) | Token types of EVerest's IdTokenType (types/authorization.yaml, everest-core 2026.10.0). |
| [`TokenEMAID`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#TokenEMAID) | Token types of EVerest's IdTokenType (types/authorization.yaml, everest-core 2026.10.0). |
| [`TokenMacAddress`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#TokenMacAddress) | Token types of EVerest's IdTokenType (types/authorization.yaml, everest-core 2026.10.0). |
| [`TokenISO14443`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#TokenISO14443) | Token types of EVerest's IdTokenType (types/authorization.yaml, everest-core 2026.10.0). |
| [`TokenISO15693`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#TokenISO15693) | Token types of EVerest's IdTokenType (types/authorization.yaml, everest-core 2026.10.0). |
| [`TokenKeyCode`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#TokenKeyCode) | Token types of EVerest's IdTokenType (types/authorization.yaml, everest-core 2026.10.0). |
| [`TokenLocal`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#TokenLocal) | Token types of EVerest's IdTokenType (types/authorization.yaml, everest-core 2026.10.0). |
| [`TokenNoAuthorization`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#TokenNoAuthorization) | Token types of EVerest's IdTokenType (types/authorization.yaml, everest-core 2026.10.0). |
| [`ErrInvalidConfig`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ErrInvalidConfig) | ErrInvalidConfig means a Config field is missing or wrong. |
| [`ErrNoEVSE`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ErrNoEVSE) | ErrNoEVSE means the EVSE number is not 1 to the profile's EVSEs. |
| [`ErrNotRunning`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ErrNotRunning) | ErrNotRunning means the station is not started, or is stopped. |
| [`ErrRunning`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ErrRunning) | ErrRunning means Start was called on a running station. |
| [`ErrNotReady`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ErrNotReady) | ErrNotReady means EVerest did not report ready before the context of Start ended. |
| [`ErrNoRelay`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ErrNoRelay) | ErrNoRelay means the network of a station without Config Relay cannot be cut. |
| [`ErrDCDemand`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ErrDCDemand) | ErrDCDemand means the station is a DC charger, where the car always asks for all the power. |
| [`ErrInvalidNetwork`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ErrInvalidNetwork) | ErrInvalidNetwork is the error that Network.Validate wraps. |
| [`ErrInvalidToken`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#ErrInvalidToken) | ErrInvalidToken means a Token is empty, too long or of an unknown type. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/station).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[DialBroker]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#DialBroker
[Enabled]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Enabled
[Station.CarFault]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.CarFault
[Station.ClearFault]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.ClearFault
[Station.DegradeNetwork]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.DegradeNetwork
[Station.Events]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.Events
[Station.Messages]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.Messages
[Station.NetworkDown]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.NetworkDown
[Station.NetworkUp]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.NetworkUp
[Station.Pause]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.Pause
[Station.PlugIn]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.PlugIn
[Station.PresentToken]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.PresentToken
[Station.RaiseFault]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.RaiseFault
[Station.Reboot]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.Reboot
[Station.Resume]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.Resume
[Station.SetDemand]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.SetDemand
[Station.Start]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.Start
[Station.Stop]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.Stop
[Station.Unplug]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station.Unplug
[Station]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/station#Station
