# mqtt

```go
import "github.com/evcorehq/virtual-evse/mqtt"
```

Package mqtt names the EVerest MQTT topics that virtual-evse uses, and holds the
small MQTT client that talks to the EVerest broker.

EVerest modules talk over MQTT. virtual-evse drives a station through two kinds
of topics (docs/upstream.md):

- The versioned EVerest API: everest_api/1/{api_type}/{module_id}/ followed by
  e2m (EVerest to module) or m2e (module to EVerest) and the message name.
  [APITopic] builds these.
- The simulated car of the EvManager module:
  everest_external/nodered/{connector_id}/carsim/cmd/... [CarTopic] builds
  these.

[Client] is an MQTT 3.1.1 client written on the standard library, with QoS 0
only: publish, subscribe with wildcards ([Match]) and keep alive. The broker
runs beside EVerest on the same host or in the same container, so QoS 0 loses
nothing in practice, and a client library from outside the standard library is
not needed. This package names the car command topics only; what each command
sends belongs to the carsim package.

## Example

```go
fmt.Println(mqtt.APITopic(mqtt.EvseManagerConsumerAPI, "evse_api_1",
    mqtt.EverestToModule, "session_event"))
fmt.Println(mqtt.APITopic(mqtt.AuthTokenProviderAPI, "token_api",
    mqtt.ModuleToEverest, "provided_token"))
```

Output:

```text
everest_api/1/evse_manager_consumer/evse_api_1/e2m/session_event
everest_api/1/auth_token_provider/token_api/m2e/provided_token
```

## Reference

| Name | What it is |
| --- | --- |
| [`APITopic`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#APITopic) | APITopic returns the topic of a versioned EVerest API message, for example everest_api/1/evse_manager_consumer/evse_api_1/e2m/session_event. |
| [`BoardErrorTopic`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#BoardErrorTopic) | BoardErrorTopic returns the topic on which the simulated power board of a connector takes its faults (YetiSimulator.cpp, everest-core 2026.10.0). |
| [`CarTopic`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#CarTopic) | CarTopic returns the command topic of the simulated car on a connector, for example everest_external/nodered/1/carsim/cmd/enable. |
| [`Match`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#Match) | Match reports whether topic matches the topic filter, with the wildcards + (one level) and # (this level and every level below) of MQTT 3.1.1 section 4.7. |
| [`ModuleErrorTopic`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#ModuleErrorTopic) | ModuleErrorTopic returns the topic on which a module of EVerest tells the others about an error of one of its implementations. |
| [`CarCommand`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#CarCommand) | CarCommand is a command topic of the simulated car. |
| [`CarEnable`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#CarEnable) | The command topics of the simulated car (EvManager, car_simulatorImpl.cpp, everest-core 2026.10.0). |
| [`CarExecuteChargingSession`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#CarExecuteChargingSession) | The command topics of the simulated car (EvManager, car_simulatorImpl.cpp, everest-core 2026.10.0). |
| [`CarModifyChargingSession`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#CarModifyChargingSession) | The command topics of the simulated car (EvManager, car_simulatorImpl.cpp, everest-core 2026.10.0). |
| [`Client`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#Client) | Client is an MQTT 3.1.1 client with QoS 0 only: it publishes at most once and subscribes at QoS 0. |
| [`Connect`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#Connect) | Connect runs the MQTT handshake on an open connection and returns the client that owns it. |
| [`Dial`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#Dial) | Dial opens a TCP connection to the broker at address (host:port), sends CONNECT with a clean session and waits for CONNACK. |
| [`Direction`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#Direction) | Direction is the direction of a versioned EVerest API topic. |
| [`EverestToModule`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#EverestToModule) | EverestToModule is a message from EVerest to the API client. |
| [`ModuleToEverest`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#ModuleToEverest) | ModuleToEverest is a message from the API client to EVerest. |
| [`Message`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#Message) | Message is one PUBLISH packet the broker delivered. |
| [`AuthTokenProviderAPI`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#AuthTokenProviderAPI) | The API types of the versioned EVerest API modules that virtual-evse uses. |
| [`EvseManagerConsumerAPI`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#EvseManagerConsumerAPI) | The API types of the versioned EVerest API modules that virtual-evse uses. |
| [`GenericErrorRaiserAPI`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#GenericErrorRaiserAPI) | The API types of the versioned EVerest API modules that virtual-evse uses. |
| [`OCPPConsumerAPI`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#OCPPConsumerAPI) | The API types of the versioned EVerest API modules that virtual-evse uses. |
| [`KeepAlive`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#KeepAlive) | KeepAlive is the keep alive interval the client announces in CONNECT. |
| [`ErrRefused`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#ErrRefused) | ErrRefused means the broker answered CONNECT with a non-zero return code (MQTT 3.1.1 section 3.2.2.3). |
| [`ErrProtocol`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#ErrProtocol) | ErrProtocol means the broker sent bytes that are not a valid MQTT 3.1.1 packet, a packet over 1 MiB, or one the client did not expect. |
| [`ErrClosed`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#ErrClosed) | ErrClosed means the client is closed or its connection was lost. |
| [`ErrSubscribeFailed`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#ErrSubscribeFailed) | ErrSubscribeFailed means the broker refused a subscription (SUBACK return code 0x80, MQTT 3.1.1 section 3.9.3). |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt).
This package is part of [`virtual-evse`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[APITopic]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#APITopic
[CarTopic]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#CarTopic
[Client]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#Client
[Match]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/mqtt#Match
