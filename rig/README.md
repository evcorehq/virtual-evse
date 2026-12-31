# Session against the conformance rig

[session.sh](session.sh) runs one full OCPP 1.6, 2.0.1 or 2.1 session of a
virtual-evse station against a CSMS of the conformance rig, and checks it.
It is the test of roadmap phase 3: boot, authorize, start, meter values and
stop, with upstream EVerest and no change to the CSMS.

```text
vevse CLI (host) --gRPC--> vevse serve (image) --MQTT--> EVerest --OCPP-J--> rig target
                                                            |
                       data/<run>/<station>/ocpp-logs <--'   checked by sessioncheck
```

## Targets

The targets are the compose files of
[evcorehq/ocpp-conformance](https://github.com/evcorehq/ocpp-conformance),
`rig/<target>/compose.yaml`. The script starts the target from an empty
database, registers the station and the token through the target's control
adapter (Octane control contract, version 1), and stops the target at the
end.

| Target | OCPP-J endpoint | What it is |
| --- | --- | --- |
| `citrineos-v2.1.0` | `ws://127.0.0.1:8081/` | CitrineOS v2.1.0 |
| `engine` | `ws://127.0.0.1:9000/` | The evcore engine: gateway, core, tcsms |
| `none` | `CSMS_URL` | A CSMS that already runs; no control adapter unless `CONTROL_URL` is set |

## Run it

Requirements: Docker with Docker Compose v2, Go, curl, OpenSSL, and a
checkout of ocpp-conformance.

```sh
docker build -f image/Dockerfile -t virtual-evse:dev .
git clone https://github.com/evcorehq/ocpp-conformance ../ocpp-conformance
rig/session.sh citrineos-v2.1.0 ../ocpp-conformance out/citrineos
rig/session.sh engine ../ocpp-conformance out/engine
OCPP_VERSION=2.1 rig/session.sh engine ../ocpp-conformance out/engine-2.1
```

`OCPP_VERSION` is `1.6` (the default), `2.0.1` or `2.1`. On a host with EVerest
in
`/opt/everest` and Mosquitto, `VEVSE_IMAGE=native` runs `vevse serve` on the
host instead of in the image. The script header lists every setting.

The station runs with the host network: EVerest reaches the target on
127.0.0.1, and its broker takes port 1883 of the host.

## A fleet

[fleet.sh](fleet.sh) runs a fleet of 3 stations with 2 sessions each:
one station each of OCPP 1.6, 2.0.1 and 2.1. One
`vevse serve --backend docker` drives them, each in a container of its own
([ADR 0015](../docs/adr/0015-fleets.md)). The script needs a CSMS that
already runs. It fails when a session fails or when a container is left at
the end:

```sh
KEEP_UP=1 rig/session.sh engine ../ocpp-conformance out/engine
rig/fleet.sh out/engine/fleet
docker compose --file ../ocpp-conformance/rig/engine/compose.yaml down --volumes
```

`KEEP_UP=1` leaves the CSMS running, and the last command stops it. The usage
report reads the control groups of Linux, so the script fails on macOS after the
fleet has ended.

`CARS=rig/cars.yml` gives each session one of the four cars in
[cars.yml](cars.yml), in place of the one script. `OCPP=2.1` runs one version,
and the script header lists the other settings. At the end the script prints
the memory and the CPU that a station of each version needed
([usage.sh](usage.sh)), and the memory that the whole machine gave up
per station. The safe number of stations comes from these figures
([docs/load-run.md](../docs/load-run.md)).

With `ENROL_ROOT_CA` the CSMS signs a certificate for each station, and the fleet
charges with security profile 3
([ADR 0026](../docs/adr/0026-the-csms-signs-the-certificates.md)):

```sh
ENROL_ROOT_CA=../ocpp-conformance/.cache/rig/tls/ca.pem \
  CSMS_URL=wss://host.docker.internal:9443/ rig/fleet.sh out/engine/fleet
```

## The check

EVerest writes every OCPP message of the station to
`<out-dir>/data/<run>/<station>/ocpp-logs/` (`render.OCPPLogDir`). Each run has
a data folder of its own.
`go run ./internal/cmd/sessioncheck` reads it and passes a step when the
station sent the request and the CSMS answered. The steps of OCPP 1.6:

| Step | Passes when the CSMS answers |
| --- | --- |
| BootNotification | `status` Accepted |
| Authorize | `idTagInfo.status` Accepted |
| StartTransaction | `idTagInfo.status` Accepted |
| MeterValues | a CALLRESULT |
| StopTransaction | a CALLRESULT |

The steps of OCPP 2.0.1 and 2.1, where one message,
TransactionEvent, reports the whole transaction (Part 2, use cases E02, E06 and
J02):

| Step | Message | Passes when the CSMS answers |
| --- | --- | --- |
| BootNotification | BootNotification | `status` Accepted |
| Authorize | Authorize | `idTokenInfo.status` Accepted |
| TransactionStarted | TransactionEvent with `eventType` Started | a CALLRESULT, with `idTokenInfo.status` Accepted when present |
| MeterValues | TransactionEvent with a `meterValue` | a CALLRESULT |
| TransactionEnded | TransactionEvent with `eventType` Ended | a CALLRESULT |

The session has no SEND message: EVerest 2026.10.0 does not implement the
periodic event streams of OCPP 2.1 (see
[docs/upstream.md](../docs/upstream.md)).

The script waits for the accepted BootNotification before it plugs in: a
token presented while the station is not yet online is authorized offline,
with no Authorize request. It stops the station only after the end of the
transaction is answered (see [docs/upstream.md](../docs/upstream.md)).

The output is in `<out-dir>`: `result.txt`, `steps.txt`, the OCPP log, the
events of the station (`events.txt`), and the logs of vevse and of the
target.

## In CI

The workflow [session.yml](../.github/workflows/session.yml) runs both targets
with both versions on pull requests that change the station or the image, every
Monday at 06:00 UTC, and by hand. Against the engine, it also runs `fleet.sh`
once: with 3 stations and the cars of `cars.yml` on a pull request, else with
100 stations and one script ([docs/load-run.md](../docs/load-run.md)). A fleet
also gets its certificates from the engine, from CitrineOS (OCPP 2.0.1 and 2.1)
and from Codetics OCPP, which [codetics.yaml](codetics.yaml) and the rig of
[evcorehq/octaneadapters](https://github.com/evcorehq/octaneadapters) start. It
builds the image with the Image workflow's cache, pins the ocpp-conformance
commit, and uploads `out/<target>` as the artifact `session-<version>-<target>`.
