# relay

```go
import "github.com/evcorehq/virtual-evse/internal/relay"
```

Only this module can import this package.

Package relay stands between a station and its CSMS, so that vevse can cut the
connection between them (ADR 0007).

A [Relay] is an HTTP reverse proxy on the loopback of this host. It passes the
WebSocket handshake on, as the station would send it to the CSMS itself, and
then copies the bytes both ways, unchanged. While the network is down it drops
every connection without a WebSocket close, as a lost network does. The station
sees an end and not a silence, so it starts to reconnect at once.

A new connection ends only after its handshake request arrived. An earlier close
gives the station a TCP reset, and an EVerest station that gets one at that
moment can stop for ever (docs/upstream.md).

## Reference

| Name | What it is |
| --- | --- |
| [`Relay`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay#Relay) | Relay passes the connections of one station on to its CSMS. |
| [`Start`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay#Start) | Start starts a relay to csmsURL. |
| [`ErrAddress`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay#ErrAddress) | ErrAddress means that the file of the relay holds no loopback address. |
| [`ErrTLS`](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay#ErrTLS) | ErrTLS means that the URL of the CSMS needs TLS. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay).
This package is part of [`virtual-evse`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Relay]: https://pkg.go.dev/github.com/evcorehq/virtual-evse/internal/relay#Relay
