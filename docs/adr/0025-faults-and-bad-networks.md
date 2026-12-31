# ADR 0025: Faults and bad networks

- **Status:** Accepted
- **Date:** 2026-12-31

Replaces the route for faults in [ADR 0006](0006-hardware-simulation.md), and
adds to [ADR 0022](0022-network-cut-with-tls.md) and
[ADR 0024](0024-same-operations-in-tui-and-cli.md).

## Context

A developer of a CSMS wants to see what it does with everything that happens at
a charger: an emergency stop, a cable that stays locked, a network that is slow
or answers nothing.

ADR 0006 wanted faults through `generic_error_raiser_API`. That module can only
raise `CommunicationFault`, `VendorError` and `VendorWarning`, so no CSMS would
see an emergency stop. The simulated board, `YetiSimulator`, has 24 useful faults
of the board and the power meter. It lists those of the connector lock too, but
it creates the error and never raises it.

The relay of ADR 0022 could only cut the connection.

## Decision

- The package `fault` holds the names of the faults and the messages for them.
  Names say what happens, such as `lock-stuck`, and not what EVerest calls it.
- Faults of the board and the power meter go to the topic of `YetiSimulator`.
- Faults of the connector lock go to the topic on which the board tells the
  other modules of EVerest about an error. This topic is internal, so only
  `mqtt` and `fault` know it, and [upstream.md](../upstream.md) lists it. When
  `YetiSimulator` raises these faults itself, they change to its topic.
- `lock-stuck` uses the error `MREC1ConnectorLockFailure`. EVerest has separate
  errors for a lock that does not open and one that does not close, but it reports
  both as `OtherError`. OCPP 1.6 section 7.6 has `ConnectorLockFailure` for them.
- The relay can also be slow, limit the bytes per second, break again and
  again, and let nothing through without an end of the connection.
- `vevse tui` has a list of actions: what can happen at a charger, in the words
  of a driver, next to the OCPP messages. Each line is a script of a few steps,
  and the list shows that script.

As before, a station only gets physical events. It never sends an OCPP message
of its own. So there is no action "expired card": the user shows a card, and the
CSMS says that it is expired.

## Alternatives

- **A patch for `YetiSimulator`.** ADR 0002 keeps upstream unchanged.
- **Our own board** (phase 9 of the roadmap). Much more work for the same OCPP
  messages.
- **`tc netem` for the network.** It needs rights that a container does not have,
  and Linux.

## Consequences

- An EVerest upgrade must check the lock faults. A test on a real station shows
  whether the CSMS still gets them.
- EVerest answers `UnlockConnector` with `Unlocked`, also while the lock is
  stuck. So this answer cannot be tested yet.
