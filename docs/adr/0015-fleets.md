# ADR 0015: Fleets of up to 100 chargers with full EVerest

- **Status:** Accepted
- **Date:** 2026-12-25

The limit to security profiles 0 and 1 is lifted by
[ADR 0023](0023-certificates-of-a-station.md).

Supersedes [ADR 0010](0010-load-testing-out-of-scope.md) and corrects the
network cut of [ADR 0005](0005-runtime.md).

## Context

ADR 0010 left load tests to a separate light simulator, because one EVerest
stack was thought to need about 1 CPU and 1 GB of memory. Those figures are
the limits in the everest-demo compose files. We measured EVerest `2026.10.0`
on 2026-12-25, with OCPP 1.6, on one machine with 4 cores and 16 GB, against
a small test CSMS:

| 100 chargers | Without containers | One container each |
| --- | --- | --- |
| All ready after | 35 s | 61 s |
| Memory per charger | 57 MB | 69 MB |
| CPU per idle charger | 2.0 % of a core | 2.2 % of a core |

All 100 chargers completed one charging session in both runs. Long runs and
periodic meter values were not measured.

A light simulator would imitate charger behaviour. That works against the
reason for this repository: OCPP traffic from production charger code.

## Decision

`vevse` runs fleets of up to 100 chargers. Every charger is an unmodified
EVerest station.

1. **One container per charger.** `vevse serve --backend docker` is the outer
   server. Each container runs the image as it is, with `vevse serve` and one
   station inside (the inner server). The outer server calls the inner one
   over the same gRPC API that Octane uses. It runs the `docker` command,
   not the Docker Engine API of ADR 0005, which would add a large client
   library. The default backend stays `process`.
2. **The fleet lives in the outer server.** Scripts, random events, speed and
   manual events drive a charger through the station API. The inner server
   does not know about them.
3. **Scripts use the words of the CLI**, one action per line. It is the
   format of `vevse run` ([ADR 0013](0013-user-surfaces.md)). A script holds
   no verdict on OCPP rules, so test cases stay in Octane
   ([ADR 0008](0008-octane-integration.md)).
4. **Speed shortens the waits of a script, from 1x to 10x.** EVerest keeps
   its normal clock, so heartbeats, retries and meter intervals stay in real
   time.
5. **A random event has a percentage: its chance per charging session.** The
   draws depend only on the seed, the charger and the session number.
6. **The station API only grows.** `station.proto` keeps every call, and the
   fleet has its own service in its own file. `vevse serve` without
   `--backend` works as before.
7. **The network cut waits for the recorder**
   ([ADR 0007](0007-ocpp-recorder.md)). ADR 0005 says that the docker backend
   can cut the network of a station. That would also cut the API of the inner
   server, and a CSMS on the same machine would stay reachable through any
   other Docker network.
8. **Octane triggers a fleet, it does not contain one.** An Octane story can
   start a fleet over gRPC and run its test cases against the CSMS meanwhile.
   Octane must give the same result on every run, so random events and charger
   behaviour stay here.

The first version covers OCPP 1.6 (since
[ADR 0017](0017-fleets-of-several-versions.md) also 2.0.1 and 2.1), one
EVSE per charger, and security profiles 0 and 1.

## Alternatives

- **All chargers in one `vevse serve`, without containers.** Faster and
  smaller, but it needs Linux with EVerest installed, and the chargers share
  one host.
- **A light charger on libocpp.** Less memory, but it drops EVerest's
  charging logic and adds C++ code to maintain.
- **Scripts, random events and speed in Octane.** One script language instead
  of two, but Octane would need a charger model, and random events work
  against its determinism and its result cache.

## Consequences

- 100 chargers need about 8 GB of memory and Docker.
- The image must be published, since a local build takes about an hour.
- A run can show how a CSMS copes with 100 chargers. It does not show its
  limit above that.
