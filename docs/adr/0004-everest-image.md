# ADR 0004: Our own container image, built from an EVerest release tag

- **Status:** Accepted. The image tag is superseded by
  [ADR 0020](0020-release-images-and-ci-jobs.md)
- **Date:** 2026-12-02

## Context

The everest-demo project publishes images
(`ghcr.io/everest/everest-demo/manager`, `mqtt-server`, `nodered`). On
2026-12-02 its compose files use tag `2025.10.0-single-phase`, while the
latest everest-core release is `2026.10.0`. The demo image also applies
build-time and run-time patches on top of everest-core.

virtual-evse must also run as a container and in a GitHub Action
([ADR 0013](0013-user-surfaces.md)).

## Decision

Build one image, `ghcr.io/evcorehq/virtual-evse`, that holds:

- EVerest, built from an everest-core release tag with the upstream build kit
  and no patches,
- an MQTT broker (Mosquitto),
- the `vevse` binary.

The image tag names both versions, for example `0.1.0-everest-2026.10.0`.
The image is multi-arch: `linux/amd64` and `linux/arm64`. EVerest supports
ARM (its own CI builds for `aarch64-linux-gnu`), so an Apple silicon Mac runs
the image natively, without Rosetta. Each architecture is built on a native
GitHub runner (`ubuntu-24.04` and `ubuntu-24.04-arm`), not under emulation.
Inside the image, `vevse` runs EVerest as local processes
([ADR 0005](0005-runtime.md)). Use the everest-demo image only in the first
spike (roadmap phase 1).

## Consequences

- No macOS build of EVerest: EVerest is Linux-only, and a port would need a
  fork. On macOS, Docker runs the `linux/arm64` image.
- One `docker run` gives a full station, with the CLI, TUI, web page and gRPC
  API.
- The same image serves the GitHub Action and the Docker runtime of a native
  `vevse`.
- We control which EVerest version we test, and we can follow releases on the
  day they appear.
- We own a C++ build in CI. It is slow, so we build the EVerest layer only
  when the pin changes and cache it.
