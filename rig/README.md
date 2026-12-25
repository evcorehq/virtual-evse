# Session against the conformance rig

[session.sh](session.sh) runs one full OCPP 1.6 session of a virtual-evse
station against a CSMS of the conformance rig, and checks it. It is the
test of roadmap phase 3 and of M1's done-when 3: boot, authorize, start,
meter values and stop, with upstream EVerest and no change to the CSMS.

```text
vevse CLI (host) --gRPC--> vevse serve (image) --MQTT--> EVerest --OCPP-J 1.6--> rig target
                                                            |
                              <data>/<station>/ocpp-logs <--'   checked by sessioncheck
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
| `engine` | `ws://127.0.0.1:9000/` | The evcore engine: gateway, core, reference CSMS |
| `none` | `CSMS_URL` | A CSMS that already runs; no control adapter unless `CONTROL_URL` is set |

## Run it

Requirements: Docker with Docker Compose v2, Go, curl, and a checkout of
ocpp-conformance.

```sh
docker build -f image/Dockerfile -t virtual-evse:dev .
git clone https://github.com/evcorehq/ocpp-conformance ../ocpp-conformance
rig/session.sh citrineos-v2.1.0 ../ocpp-conformance out/citrineos
rig/session.sh engine ../ocpp-conformance out/engine
```

On a host with EVerest in `/opt/everest` and Mosquitto, `VEVSE_IMAGE=native`
runs `vevse serve` on the host instead of in the image. The script header
lists every setting.

The station runs with the host network: EVerest reaches the target on
127.0.0.1, and its broker takes port 1883 of the host.

## Several stations at once

[stations.sh](stations.sh) runs one session on each of 3 stations at the
same time. One `vevse serve --backend docker` drives them, each in a
container of its own ([ADR 0015](../docs/adr/0015-fleets.md)). The script
needs a CSMS that already runs, and fails when a container is left at the
end:

```sh
KEEP_UP=1 rig/session.sh engine ../ocpp-conformance out/engine
rig/stations.sh out/engine/stations
```

## The check

EVerest writes every OCPP message of the station to
`<data>/<station>/ocpp-logs/` (`render.OCPPLogDir`).
`go run ./internal/cmd/sessioncheck` reads it and passes a step when the
station sent the request and the CSMS answered:

| Step | Passes when the CSMS answers |
| --- | --- |
| BootNotification | `status` Accepted |
| Authorize | `idTagInfo.status` Accepted |
| StartTransaction | `idTagInfo.status` Accepted |
| MeterValues | a CALLRESULT |
| StopTransaction | a CALLRESULT |

The script waits for the accepted BootNotification before it plugs in: a
token presented while the station is not yet online is authorized offline,
with no Authorize request. It stops the station only after StopTransaction
is answered (see [docs/upstream.md](../docs/upstream.md)).

The output is in `<out-dir>`: `result.txt`, `steps.txt`, the OCPP log, the
events of the station (`events.txt`), and the logs of vevse and of the
target.

## In CI

The workflow [session.yml](../.github/workflows/session.yml) runs both
targets on pull requests that change the station or the image, every
Monday at 06:00 UTC, and by hand. Against the engine it also runs
`stations.sh`. It builds the image with the Image
workflow's cache, pins the ocpp-conformance commit, and uploads
`out/<target>` as the artifact `session-<target>`.
