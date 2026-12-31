# relay

```go
import "github.com/evcorehq/virtual-evse/internal/relay"
```

Only this module can import this package.

Package relay stands between a station and its CSMS, so that vevse can cut or
degrade the connection between them (ADR 0022 and 0025).

A [Relay] is an HTTP proxy on the loopback of this host. EVerest opens its
connection with the method CONNECT, because its environment names the relay
([Relay.Env]). The relay then copies the bytes both ways, unchanged. So it works
with ws and with wss, the station itself checks the certificate of the CSMS, and
the OCPP settings of the station have the real address.

While the network is down the relay ends every connection without a WebSocket
close, as a lost network does, and refuses new ones. The station sees an end and
not a silence, so it starts to reconnect at once. [Conditions] describe a
network that is slow, breaks again and again, or lets nothing through.

The station never gets a TCP reset. An EVerest station that gets one right after
its WebSocket handshake can stop for ever (docs/upstream.md).

## Reference

| Name | What it is |
| --- | --- |
| [`Conditions`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay#Conditions) | Conditions describe a bad network. |
| [`Relay`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay#Relay) | Relay passes the connections of one station on to its CSMS. |
| [`Start`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay#Start) | Start starts a relay on a free port. |
| [`EnvProxy`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay#EnvProxy) | EnvProxy is the environment variable from which libwebsockets, the WebSocket client of EVerest, takes its HTTP proxy. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay).
This package is part of [`virtual-evse`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Conditions]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay#Conditions
[Relay.Env]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay#Relay.Env
[Relay]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay#Relay
