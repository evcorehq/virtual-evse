# 0022. The network cut is an HTTP proxy

- Status: Accepted
- Date: 2026-12-31

Supersedes the section "Network cut first" of
[ADR 0007](0007-ocpp-recorder.md).

## Context

The relay of ADR 0007 took the place of the CSMS: the station had the address of
the relay in its OCPP settings. That had these faults.

- It worked with `ws://` only. With `wss://` the station would check the
  certificate of the relay, and not the one of the CSMS.
- `network-down` cut nothing after the CSMS changed the network profile (OCPP
  2.0.1 and 2.1 Part 2, use cases B09 and B10): the station then had the real
  address.
- A station forgot what the CSMS configured when it started with the relay once
  and without it the next time, because its address changed.
- A CSMS could not raise the security profile from 1 to 2, because the new
  connection also went to the relay.

libwebsockets, the WebSocket client of EVerest, takes an HTTP proxy from the
environment variable `http_proxy`, and uses `CONNECT` for `ws` and `wss`
([upstream.md](../upstream.md)).

## Decision

The relay is an HTTP proxy with the method `CONNECT` only. EVerest gets it in its
environment, and its settings always have the address of the CSMS.

- The relay copies bytes. The station does the TLS handshake with the CSMS and
  checks its certificate and its host name, as without a relay.
- `network-down` ends every connection without a WebSocket close and answers new
  ones with 503. `network-up` ends that.
- libwebsockets 5.0.0 reads the variable wrong, so its value is a name below
  `.localhost`. The image has `libnss-myhostname`, which resolves such names. The
  process backend refuses a start with the relay where they do not resolve.

## Alternatives

- **The relay ends TLS on both sides**, as ADR 0007 planned. The station would
  trust a second certificate authority, and its check of the CSMS would test
  nothing.
- **Rules of the kernel, such as iptables.** They need more rights than a station
  has.

## Consequences

- Every security profile works with the relay, so a fleet can use them all.
- A recorder of single frames needs another way for `wss`. Today the log of
  EVerest gives the frames.
- A native installation of EVerest needs a system that resolves names below
  `.localhost`, for the relay only.
