# ADR 0010: Load testing is out of scope

- **Status:** Superseded by [ADR 0015](0015-fleets.md)
- **Date:** 2026-12-02

## Context

One EVerest stack needs about 1 CPU and 1 GB of memory (the everest-demo
defaults `EVEREST_MANAGER_CPUS='1.0'` and `EVEREST_MANAGER_MEMORY='1024mb'`).
Load tests need hundreds or thousands of stations.

## Decision

virtual-evse targets realism for a few stations per test. Load tests use a
separate light simulator built on the Go OCPP libraries. That tool is not part
of this repository.

## Consequences

- The design can favour realism over footprint.
- Multi-station stories in Octane stay small (a few stations).
