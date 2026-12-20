# ADR 0008: Integration with Octane

- **Status:** Accepted, updated 2026-12-20 by
  [ADR 0014](0014-licence-mit.md)
- **Date:** 2026-12-02

## Context

Octane runs `.story` test cases against a CSMS. Today it plays the station and
scripts every OCPP frame. The goal is that test cases stay in Octane and that
virtual-evse executes the charger logic.

virtual-evse uses the MIT License ([ADR 0014](0014-licence-mit.md)). Until
2026-12-20 it used the AGPL ([ADR 0001](0001-licence.md)), which kept Octane
from importing virtual-evse Go packages. That limit is gone.

## Decision

- Test cases stay in Octane as `.story` files. virtual-evse has no scenario
  format of its own.
- virtual-evse holds the EVerest runtime and the station API. The `vevse`
  service serves the API over gRPC. The `.proto` file is the contract.
- Octane uses a gRPC client generated from the `.proto` file. It may import
  the Go client that virtual-evse publishes, or generate its own.
- Octane gets a station backend switch per story (`scripted` or
  `virtual-evse`) and a set of behaviour keywords that call the station API.
- Behaviour keywords use the same words for every OCPP version, because
  physical events (plug in, present a token) do not depend on the version.
  Assertions on frames stay version-specific.

## Consequences

- The Octane binary does not need Docker for the wire tier.
- The `.proto` file has the licence of the rest of the repository (MIT), so
  Octane can generate its client from it or import ours.
- Changes in Octane (backend switch, client, keywords, stories) are Octane
  pull requests, planned in docs/roadmap.md, phase 6.
- Octane's cache key for a behaviour-tier story must include the EVerest
  version and the image digest.
