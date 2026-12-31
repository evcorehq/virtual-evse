# ADR 0027: Ready-made types of charger

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

The hardware of a station was in its profile: the EVSEs, the EVerest connector
type and the current. To test a home wall box or a post with two sockets, the
user had to know the names of EVerest and the usual values. Every station had
three phases, but many chargers at home have one.

## Decision

- The package `charger` has a list of types. A type has the number of EVSEs, the
  connector, the current and the phases. The types are typical ones and copy no
  product.
- `--charger NAME` takes the place of the hardware in the profile. It also sets
  the model, so the CSMS sees which type it is. The identity, the address, the
  security and the vendor stay those of the profile.
- The client puts the type in the profile. The gRPC API has no field for it: the
  server gets a complete profile, as before.
- A station of a fleet has one EVSE, so a type with more gives a fleet one EVSE
  for each station.
- The profile has the field `phases`: 1 or 3. Without it a station has three, so
  the profiles of earlier versions stay valid.
- The forms of `vevse tui` offer the types as a selection
  ([ADR 0024](0024-same-operations-in-tui-and-cli.md)).

The list has AC types only. DC types need the DC modules of EVerest in the image,
and a network with IPv6 for ISO 15118. They are the next step.

## Alternatives

- **A profile file for each type in `examples`.** The user must copy a file and
  then change the address and the identity in it. A fleet and the TUI could not
  offer a selection.
- **A field `charger` in the profile.** Then a profile can name a type and also
  have hardware of its own, and somebody must know which of the two counts.

## Consequences

- Another type is one more entry in `charger`.
- EVerest reports three phases for each EVSE in OCPP 2.0.1 and 2.1, also with one
  phase. [upstream.md](../upstream.md) has the details.
