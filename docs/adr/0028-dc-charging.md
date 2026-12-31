# ADR 0028: DC charging

- **Status:** Accepted
- **Date:** 2026-12-31

Adds to [ADR 0006](0006-hardware-simulation.md) and
[ADR 0027](0027-types-of-charger.md).

## Context

A CSMS has to handle fast and ultra-fast chargers. They charge with direct
current. There the car and the charger talk to each other over IPv6 (DIN SPEC
70121 and ISO 15118), and the car says how much it wants.

EVerest has simulated modules for all of it. The car finds the charger with a
message to everybody on the network interface (SDP), and the first charger that
waits for a car answers. On the network of Docker that can be the charger of
another station.

## Decision

- The profile has the fields `dcPowerW` and `dcVoltageV`. With them each EVSE of
  the station is a DC one. A station has no mix of AC and DC.
- The charger offers DIN SPEC 70121 and ISO 15118-2, with a card to authorize.
  Plug & Charge and ISO 15118-20 need certificates, and are not part of this.
- Each EVSE has a network link of its own, a pair of virtual interfaces. Both ends
  are in the container of the station. So a car reaches only its charger, and
  nothing goes out to the network.
- To make the link, the container of a DC station gets the right `NET_ADMIN`, for
  its own network only. The containers of AC stations do not get it. In the
  image, the program `vevse` can use this right also when it does not run as root.
- The simulated car always asks for all the power of the charger. EVerest reads
  what the car wants when it starts, so `SetDemand` gives an error.

## Alternatives

- **The loopback interface.** It has no route for messages to everybody, and only
  `NET_ADMIN` can add one. All EVSEs of a station would share it.
- **The network of Docker.** It has no IPv6 by default, and two cars that arrive
  at the same time can get the charger of the other one.
- **A Docker network for each station.** Docker has addresses for about 30
  networks, and a fleet has up to 100 stations.

## Consequences

- DC needs a Linux kernel with IPv6. Without it the start gives an error that says
  so.
- `vevse serve` in a container needs `docker run --cap-add NET_ADMIN` for a DC
  station.
- The image has five more modules of EVerest, and the packages `iproute2` and
  `libcap2-bin`.
