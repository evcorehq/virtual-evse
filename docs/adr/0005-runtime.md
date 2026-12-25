# ADR 0005: Runtime: native or Docker

- **Status:** Accepted, updated 2026-12-25 by [ADR 0015](0015-fleets.md)
- **Date:** 2026-12-02

## Context

Each station needs an EVerest manager and an MQTT broker. Tests must start,
stop, restart and isolate stations, and cut their network. The project owner
wants virtual-evse to run natively and from a container. EVerest itself runs
on Linux only.

## Decision

`vevse` has one runtime interface with two backends:

| Backend | Where | How a station runs |
| --- | --- | --- |
| `docker` (default) | Linux, macOS, Windows with Docker | One container per station from the virtual-evse image ([ADR 0004](0004-everest-image.md)), on its own network, started through the Docker Engine API |
| `process` | Linux with EVerest installed, and inside our image | The EVerest manager and the broker run as child processes |

So "native" means the `vevse` binary runs on the host. On Linux it can also
run EVerest natively with the `process` backend. On macOS and Windows it uses
the `docker` backend.

## Consequences

- Stations do not share state, so tests can run in parallel.
- The recorder ([ADR 0007](0007-ocpp-recorder.md)) cuts the connection to the
  CSMS, with both backends ([ADR 0015](0015-fleets.md)).
- Octane needs Docker only for the behaviour tier.
- Kubernetes can come later as a third backend.
