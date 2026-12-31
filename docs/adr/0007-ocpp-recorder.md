# ADR 0007: OCPP recorder outside EVerest

- **Status:** Accepted, updated 2026-12-26 (network cut). The network cut is
  superseded by [ADR 0022](0022-network-cut-with-tls.md)
- **Date:** 2026-12-02

## Context

Octane asserts on OCPP frames. We can get the frames from EVerest logs or from
the wire.

## Decision

Put a WebSocket proxy between the station and the CSMS. It forwards the
subprotocol and the frames unchanged, records each frame with a time stamp and
direction, and can delay or drop frames on request. It reuses Octane's
transport and wire packages where they fit.

### Network cut first (2026-12-26)

Fleets need the network cut and no recorded frames ([ADR 0015](0015-fleets.md)):
EVerest's own message log already gives the frames. So the first part of the
proxy is `internal/relay`, an HTTP reverse proxy of the Go standard library:

- It runs beside EVerest, on the loopback, also inside the container of a
  station. It changes only `Host` and `Origin`, which must name the CSMS.
- A cut ends every connection without a WebSocket close. A new connection ends
  after its handshake request, without an answer: an earlier end can stop
  EVerest for ever ([upstream.md](../upstream.md)). The station notices at
  once. A network that swallows the packets is not simulated.
- It is off by default, since the station then has the address of the relay in
  `CentralSystemURI`. The stations of a fleet always have it.
- It passes on `ws://` only, for security profiles 0 and 1.

Recording, delaying and dropping single frames stay open.

## Consequences

- One recorder works for every OCPP version and does not depend on the EVerest
  log format.
- For security profiles 2 and 3 the proxy ends TLS on both sides. The station
  must trust the proxy CA, and the CSMS must accept the proxy client
  certificate. The renderer sets this up.
- The CSMS sees the proxy address, not the container address.
