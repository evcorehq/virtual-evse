# Roadmap

Last reviewed: 2026-12-29.

Each phase ends with a check that anyone can repeat. Each phase is one or more
small pull requests. Work in Octane is marked "(Octane)".

## Phase 0: Design

- README, design, roadmap, upstream facts, ADRs 0001 to 0013, agent rules.

Done when: the pull request is merged.

## Phase 1: Spike on upstream EVerest

- Run the everest-demo image and `config-sil-ocpp-multi.yaml` against
  CitrineOS (the version pinned in Octane's `test/reference`) with OCPP 1.6
  (`Mode: Only1.6`), 2.0.1 and 2.1 (`Mode: Only2`, with
  `InternalCtrlr.SupportedOcppVersions` set to one version).
- Check whether that CitrineOS release accepts OCPP 2.1. If not, record it
  and use another 2.1 CSMS for that version.
- Drive one charging session by hand over MQTT: plug in, present a token,
  charge, unplug.
- Confirm or correct every row in docs/upstream.md.
- Build our own EVerest image from the `2026.10.0` tag, for `linux/amd64`
  and `linux/arm64`, and pin it in `EVEREST_VERSION`
  ([ADR 0004](adr/0004-everest-image.md)).

Done when: the station boots and completes one session with OCPP 1.6, 2.0.1
and 2.1, from our own image, and the steps are written in
[spike/README.md](../spike/README.md).

## Phase 2: Go module skeleton

- `go.mod` (`github.com/evcorehq/virtual-evse`), Makefile, golangci config,
  markdownlint, CI, Full tests and Security workflows, the same as the
  sibling repositories.
- Packages: `profile` (station profile), `render` (EVerest config),
  `backend` (runtime interface, Docker), `mqtt`.

Done when: `make test` and `make lint` pass, and `render` produces configs
that start EVerest for one AC EVSE with 1.6, 2.0.1 and 2.1.

Status (2026-12-20): the module, the tooling and the four packages are in.
`make test` and `make lint` pass. The rendered files are checked by unit
tests only. Starting EVerest from them needs the image and the runtime of
phase 3, so that check moves there.

## Phase 3: Station API and CLI

- `station` package: `Start`, `Stop`, `PlugIn`, `Unplug`, `PresentToken`,
  `SetDemand`, `Pause`, `Resume`, `Events`.
- `carsim` package: the only place that knows car command strings
  ([ADR 0006](adr/0006-hardware-simulation.md)).
- `vevse serve` with the gRPC API; the `.proto` file is the contract
  ([ADR 0008](adr/0008-octane-integration.md)).
- `vevse` CLI (cobra) as a gRPC client, with `--server`, `--output json`,
  stable exit codes and `vevse run <file>`
  ([ADR 0013](adr/0013-user-surfaces.md)).
- The virtual-evse image with EVerest, the broker and `vevse`, and the
  `process` and `docker` runtime backends ([ADR 0004](adr/0004-everest-image.md),
  [ADR 0005](adr/0005-runtime.md)).

Done when: plug in, token, charge, unplug run against a reference CSMS for
1.6, 2.0.1 and 2.1, from a native CLI to a server in the container, and from
the CLI inside the container.

## Phase 4: OCPP recorder

- Done in phase F6: the relay that cuts the network (`internal/relay`).
- WebSocket proxy with a frame stream, time stamps and direction
  ([ADR 0007](adr/0007-ocpp-recorder.md)).
- Frame delay and drop on request.
- `Frames()` in the station API.

Done when: the phase 3 test asserts on the recorded frames, and a test drops
one frame and sees the station retry.

## Fleets (phases F1 to F8)

Up to 100 chargers with full EVerest ([ADR 0015](adr/0015-fleets.md)). These
phases come before phase 5 and use phase 4.

| Phase | Deliverable | Done when |
| --- | --- | --- |
| F1 | `vevse serve --backend docker`, one container per station; the image on `ghcr.io` | CI runs 3 stations at once against the engine |
| F2 | Scripts and speed (`vevse run`), `CarFault`, `RebootStation`, the OCPP message stream | One station runs a script at 10x |
| F3 | `vevse fleet` with manual events and a summary | A fleet runs to the end and reports each session |
| F4 | Random events | The same seed gives the same draws |
| F5 | `vevse tui` for a fleet | Everything of F3 and F4 works from the TUI |
| F6 | The relay of the recorder (phase 4) in each container: network cuts | A charger loses the CSMS and reconnects during a session |
| F7 | A safe number of chargers, and a guard ([ADR 0016](adr/0016-protect-the-machine.md)) | An overloaded machine stops chargers, not programs of the user |
| F8 | OCPP 1.6, 2.0.1 and 2.1 in one fleet ([ADR 0017](adr/0017-fleets-of-several-versions.md)) | CI runs the three versions at once against the engine |

100 chargers run against the engine ([load-run.md](load-run.md)). After that,
Octane stories can start a fleet and run test cases while it charges (Octane,
with phase 6).

## Phase 5: TUI, web page and GitHub Action

- Done on 2026-12-31: `vevse tui` (phase F5) also for single stations, with the
  same operations as the CLI.
- `vevse serve --http`: a very basic page with the same view and buttons,
  built with templ, htmx (with server-sent events for live frames) and
  Alpine.js, all embedded in the binary.
- Done on 2026-12-29, without an Action of our own: a job for GitHub Actions and
  one for GitLab CI ([ci.md](ci.md)), and an image per release.
- Done on 2027-01-01, from the next release: binaries for Linux and macOS, and
  Linux packages.

Done when: the same session can be driven from the CLI, the TUI, the web page
and a GitHub Actions workflow, and a release has the binaries.

## Phase 6: Octane behaviour tier (Octane)

- Octane ADR for the behaviour tier and the station backend switch
  (`Station-Mode: virtual-evse`).
- gRPC client in Octane, generated from the virtual-evse `.proto` file or
  imported from virtual-evse ([ADR 0014](adr/0014-licence-mit.md)).
- Behaviour keywords (plug in, present a token, unplug, fault) and observation
  keywords (`station "CP01" sends StartTransaction within 30 seconds`).
- Separate tier in the report ([ADR 0009](adr/0009-behaviour-tier-reporting.md)).
- Cache key includes the EVerest version and image digest.
- First behaviour stories for OCPP 1.6: boot, plug-in-first and
  identification-first transactions, remote start and stop.

Done when: Octane runs the first behaviour stories against CitrineOS in CI.

## Phase 7: Faults and lifecycle

- Done: `Reboot`, `NetworkDown`, `NetworkUp`, `DegradeNetwork`, `RaiseFault` and
  `ClearFault` ([ADR 0025](adr/0025-faults-and-bad-networks.md)).
- Done: security profiles 1, 2 and 3 (ADR 0022 and 0023). The recorder does not
  end TLS.

Done when: Octane has behaviour stories for a fault during charging, a reboot
during a transaction, offline charging with queued messages, and each
security profile.

## Phase 8: Follow upstream automatically

- Weekly workflow that bumps `EVEREST_VERSION`, builds the image and runs the
  suite ([ADR 0012](adr/0012-following-upstream.md)).
- Compatibility table in the README.

Done when: a bump pull request is opened and tested without manual steps.

## Phase 9: Own hardware layer (only if needed)

- Implement `evse_board_support_API`, `ev_board_support_API` and
  `powermeter_API` in Go, for scenarios the upstream simulators cannot
  express (exact control pilot states, meter drift, relay faults).

Done when: the station API works the same on both hardware layers.

## Phase 10: More of the protocol

- Behaviour stories for OCPP 2.0.1 and 2.1, when Octane has keywords for
  them ([ADR 0011](adr/0011-ocpp-version-order.md)).
- Plug and Charge, and ISO 15118-20, which need certificates. DC charging with
  ISO 15118-2 works ([ADR 0028](adr/0028-dc-charging.md)).
- Behaviour stories for evcore-ocpp as soon as it accepts connections.
