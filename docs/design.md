# Design

Last reviewed: 2026-12-25. EVerest reference: everest-core `2026.10.0`.

## Goal

Test a CSMS against a charging station that behaves as close to a real one as
possible: one station in one scenario, or a fleet of up to 100 chargers.

In scope:

- OCPP 1.6, 2.0.1 and 2.1, chosen per station.
- One or more EVSEs per station, AC or DC.
- Physical scenarios: plug in, present a token, charge, pause, stop, unplug,
  hardware faults, reboot, network loss.
- Security profiles 0 to 3.
- A record of every OCPP frame, for assertions in Octane.
- Fleets of up to 100 chargers with scripts, random events and manual events
  ([ADR 0015](adr/0015-fleets.md)).

Out of scope:

- Load tests with more than 100 chargers.
- Exact frame control and malformed frames. These belong to the Octane wire
  tier.
- Real hardware (hardware in the loop). EVerest supports it, so it can come
  later.

## How EVerest runs in simulation

EVerest is a set of C++ modules. The manager process starts the modules that a
YAML file lists and connects them. The modules talk over MQTT.

For software in the loop (SIL), EVerest swaps the hardware drivers for
simulators. The relevant modules in everest-core `2026.10.0`:

| Module | Role |
| --- | --- |
| `OCPPmulti` | OCPP 1.6, 2.0.1 and 2.1 (libocpp). Setting `Mode`: `Only1.6`, `Only2`, `Prefer1.6`, `Prefer2` |
| `EvseManager` | Charging logic of one EVSE |
| `Auth` | Token handling and EVSE selection |
| `YetiSimulator` | Simulated power board: control pilot, relays, power meter |
| `EvManager` | Simulated car, driven by a command list |
| `SlacSimulator` | Simulated SLAC link for ISO 15118 |
| `Evse15118D20`, `Ev15118` | The charger and the car that talk to each other in DC charging |
| `DCSupplySimulator`, `IMDSimulator`, `OVMSimulator` | Simulated DC power supply, isolation monitor and over-voltage monitor |
| `ocpp_consumer_API` and other `*_API` modules | Versioned MQTT interfaces for outside clients |

Upstream ships SIL configurations in `config/`, for example
`config-sil-ocpp.yaml` (1.6), `config-sil-ocpp201.yaml` (2.x) and
`config-sil-ocpp-multi.yaml` (OCPPmulti, two EVSEs). We start from these.

## Parts

```text
+----------------------------- vevse (one binary) ---------------------------+
|                                                                            |
|  Surfaces:  CLI  |  TUI  |  gRPC API                                       |
|                         |                                                  |
|                         v                                                  |
|  Station API --> Scenario driver (MQTT) --> EVerest MQTT broker            |
|      |                                                                     |
|      +--> Station profile --> Config renderer --> EVerest config files     |
|      |                                                                     |
|      +--> Runtime: process backend | docker backend                        |
|      |                                                                     |
|      +--> OCPP recorder: WebSocket proxy station <-> CSMS --> frame stream |
+----------------------------------------------------------------------------+
```

1. **Station profile.** A JSON file with the fields of `vevse.v1.Profile`: OCPP
   version, station identity, CSMS URL, security profile and credentials,
   number of EVSEs, connector type, maximum current, vendor, model, firmware
   version.
2. **Config renderer.** Turns a profile into the files EVerest reads: the
   manager YAML for the `OCPPmulti` module, plus the OCPP settings: the legacy
   1.6 JSON file (`ChargePointConfigPath`) or the device model component
   files (`DeviceModelConfigPath`), which serve 1.6 and 2.x. For 2.x the
   renderer writes only the values that differ (`device-model.json`), and the
   runtime lays them over the component files of the EVerest installation
   (`render.ComponentConfig`). Templates start from the upstream SIL files of
   the pinned EVerest release.
3. **Runtime.** Starts, stops and restarts stations. The `process` backend
   runs EVerest and the broker as child processes (Linux, and inside our
   image). The `docker` backend runs one container per station from our
   image ([ADR 0005](adr/0005-runtime.md)).
4. **Scenario driver.** Publishes physical events on MQTT and waits for EVerest
   events.
5. **OCPP recorder.** A WebSocket proxy between EVerest and the CSMS. It
   will record every frame with a time stamp and the direction, and delay or
   drop frames ([ADR 0007](adr/0007-ocpp-recorder.md)). Today there is only the
   network cut (`internal/relay`), an HTTP proxy that works with TLS too
   ([ADR 0022](adr/0022-network-cut-with-tls.md)).
6. **Station API.** The Go package that every surface calls. The surfaces
   never talk to EVerest or Docker directly.
7. **Surfaces.** The CLI, the TUI and the gRPC API
   ([ADR 0013](adr/0013-user-surfaces.md)). Octane uses the gRPC API through
   a generated client. The MIT licence lets it import our Go client
   ([ADR 0014](adr/0014-licence-mit.md)).

## How people use it

| Way | Example |
| --- | --- |
| CLI, native | `vevse station start --profile station.json`, then `vevse evse plug-in --station cp001 --evse 1` |
| CLI, script | `vevse run session.txt --station cp01 --speed 10` (one action per line) |
| TUI | `vevse tui`: stations, EVSE states and live OCPP frames, with keys for plug in, token, unplug, fault |
| Docker | `vevse serve --backend docker`: one container per station |
| CI | A job in the image, on GitHub Actions or GitLab CI ([ci.md](ci.md)) |
| Octane | A behaviour-tier story; Octane calls `vevse serve --grpc` |

A long-running `vevse serve` owns the stations. The TUI and every single CLI
command are clients of that server over the gRPC API, found with
`--server` or `VEVSE_SERVER`. The CLI and the server can each run natively or
in a container, for example:

```text
docker run -d -p 127.0.0.1:50051:50051 ghcr.io/evcorehq/virtual-evse:0.6.0
vevse --server 127.0.0.1:50051 station start --profile station.json   # native CLI
docker exec <container> vevse evse plug-in --station cp001 --evse 1   # CLI in the container
```

## Station API

The API speaks in physical terms. It never sends an OCPP message itself.

| Call | Physical meaning | EVerest interface (first version) |
| --- | --- | --- |
| `Start`, `Stop` | Power the station on or off | Runtime |
| `Reboot` | Hard power cycle | Runtime |
| `NetworkDown`, `NetworkUp` | Cut or restore the uplink | Relay (`internal/relay`) |
| `PlugIn(evse)` | Car connects the cable | `EvManager` command list |
| `Unplug(evse)` | Car disconnects | `EvManager` command list |
| `PresentToken(evse, idToken)` | Driver shows an RFID card | `auth_token_provider_API` |
| `SetDemand(evse, amps, phases)` | Car asks for power | `EvManager` command list |
| `Pause(evse)`, `Resume(evse)` | Car pauses or resumes | `EvManager` command list |
| `CarFault(evse)` | Car leaks current to earth | `EvManager` command list |
| `Messages()` | Stream of the OCPP messages | The message log of EVerest |
| `Events()` | Stream of EVSE state changes | `evse_manager_consumer_API` |

The car simulator commands (for example `iec_wait_pwr_ready`,
`draw_power_regulated 16,3`, `unplug`) and their MQTT topic
`everest_external/nodered/{connector_id}/carsim/cmd/execute_charging_session`
are not part of the versioned EVerest API. We wrap them in one package, so a
change upstream touches one place
([ADR 0006](adr/0006-hardware-simulation.md)).

## Fleets

A fleet is up to 100 chargers that run the same script
([ADR 0015](adr/0015-fleets.md)).

```text
vevse CLI --+
            +-- gRPC --> vevse serve --backend docker -- gRPC --> container cp001
vevse tui --+            scripts, random events,       +-------> container cp002
                         speed, manual events          +-------> ... cp100
```

- The outer server starts one container per charger and passes station calls
  on. Each container runs the image as it is: `vevse serve` with one EVerest
  station.
- A script holds one physical action per line, and waits. One pass is one
  charging session.
- A random event has a chance per charging session. The same seed gives the
  same draws.
- The stations can speak several OCPP versions, in sequence or at random
  ([ADR 0017](adr/0017-fleets-of-several-versions.md)).
- The speed, 1x to 10x, shortens the waits only. EVerest keeps its normal
  clock.
- The roadmap (phases F1 to F8) says what exists.

## Flow of one test

1. Octane loads a story with `Station-Mode: virtual-evse` and a station
   profile.
2. virtual-evse renders the EVerest config and starts the station.
3. EVerest connects to the CSMS through the recorder and sends
   BootNotification.
4. The story runs physical steps through the station API.
5. Octane asserts on the recorded frames: which messages, in which order,
   within which time.
6. virtual-evse stops the station and keeps the logs as test artefacts.

## Integration with Octane

Octane keeps the test cases. virtual-evse executes the charger logic
([ADR 0008](adr/0008-octane-integration.md)).

| | Wire tier (Octane today) | Behaviour tier (with virtual-evse) |
| --- | --- | --- |
| Who produces OCPP | Octane keywords | EVerest |
| Story steps | `station "CP01" sends Authorize with idTag "X"` | `the driver presents id token "X" at EVSE 1` |
| Assertions | CSMS responses | Frames in both directions, order, timing |
| Good for | Exact conformance, negative tests | Realistic sequences, retries, faults |
| Determinism | High | Lower: needs time windows |
| Needs | Octane binary | Octane, Docker, EVerest image |

Behaviour-tier results are reported apart from the wire conformance claim
([ADR 0009](adr/0009-behaviour-tier-reporting.md)). A behaviour-tier failure
can come from EVerest, not from the CSMS.

## Limits

- Timing is real time. Tests use time windows, not exact times.
- The power and meter values come from the simulator model, not from physics.
- An EVerest bug shows up as a station bug. We report it upstream and do not
  patch it locally ([ADR 0002](adr/0002-upstream-everest-unchanged.md)).
