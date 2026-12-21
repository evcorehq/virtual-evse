# virtual-evse

A virtual charging station for testing OCPP central systems (CSMS). It runs
the real [EVerest](https://github.com/EVerest/everest-core) charging stack with
simulated hardware, so the OCPP traffic comes from production charger code, not
from a script.

Status: roadmap phase 2, the Go module skeleton. The packages `profile`,
`render`, `backend` and `mqtt` exist; the station API and the `vevse` binary
come in phase 3. The phase 1 spike in [spike/](spike/README.md) runs EVerest
against CitrineOS.

## Why

A CSMS must work with real chargers. Scripted simulators send the messages that
the test author wrote. They do not show how a real charger orders its messages,
retries, reconnects or reacts to faults. virtual-evse closes that gap:

- EVerest runs the charger logic: EVSE state machine, authorization, OCPP
  (libocpp) for 1.6, 2.0.1 and 2.1.
- virtual-evse simulates the physical world: the car, the cable, the driver
  with an RFID card, the power board, the network.
- A test describes physical events ("the EV plugs in", "the driver presents
  card X"). EVerest decides which OCPP messages to send.

## How to use it

One binary, `vevse`, with several surfaces
([ADR 0013](docs/adr/0013-user-surfaces.md)):

- **CLI** (the main one): `vevse evse plug-in --evse 1`, scripts with
  `vevse run`.
- **TUI** for interactive work in a terminal, built with the
  [Charm](https://github.com/charmbracelet) libraries.
- **Native or Docker**: the binary on the host, or the
  `ghcr.io/evcorehq/virtual-evse` image with EVerest inside.
- **GitHub Action** to start a station in CI.
- **A very basic web page** with the station state and buttons, built with
  templ, htmx and Alpine.js.
- **gRPC API** for Octane and other programs.

## Where it fits

```text
  Octane story (.story)            behaviour tier
        |
        v
  Octane runner --- gRPC API -----> virtual-evse ---> EVerest (container)
        ^                                 |                   |
        |                          OCPP recorder <------------+  OCPP-J
        +--------- recorded frames -------+                   |
                                                              v
                                                   CSMS under test
                                                   (for example evcore-ocpp)
```

- [Octane](https://github.com/evcorehq/octane) holds the test cases. Today
  it plays the station itself and scripts every OCPP frame (the wire tier).
  virtual-evse becomes its most realistic station backend (the behaviour
  tier).
- evcore-ocpp, the CSMS-side OCPP engine, is the main system under test. Any
  OCPP-J CSMS works.

## Packages

Module `github.com/evcorehq/virtual-evse`, Go 1.26 or later.

| Package | Job |
| --- | --- |
| [`profile`](profile) | One station: OCPP version, identity, CSMS URL, security profile, EVSEs |
| [`render`](render) | The files EVerest reads for a profile |
| [`backend`](backend) | Start and stop a station (docker backend) |
| [`mqtt`](mqtt) | The EVerest MQTT topic names |

```go
files, err := render.Render(profile.Profile{
    OCPPVersion:   profile.OCPP201,
    StationID:     "cp001",
    CSMSURL:       "ws://localhost:8081/",
    EVSEs:         1,
    ConnectorType: "cType2",
    MaxCurrentA:   32,
    Vendor:        "evcore",
    Model:         "virtual-evse",
})
// files["config.yaml"] is the EVerest manager configuration,
// files["device-model.json"] the OCPP 2.0.1 settings.
```

The module uses only the standard library today. [AGENTS.md](AGENTS.md)
lists the `make` targets.

## Image

[image/Dockerfile](image/Dockerfile) builds the virtual-evse image
([ADR 0004](docs/adr/0004-everest-image.md)): EVerest built from the
everest-core release tag with the upstream build kit and no patches, and the
Mosquitto broker. Only the EVerest modules that the rendered configuration
uses are built. The `vevse` binary joins the image with the station API.

```sh
docker build -f image/Dockerfile -t virtual-evse:dev .
image/check.sh virtual-evse:dev
```

The first build compiles EVerest and takes about an hour on four cores.
On `linux/arm64` the everest-ci base image prints that the architecture is
not officially supported. EVerest builds and its modules load there (the
`Image` workflow checks it), but upstream does not test that platform, so
on Apple silicon treat a failure as possibly arm64-specific. The
`Image` workflow builds `linux/amd64` and `linux/arm64`, each on a native
runner, and caches the EVerest layer.

## Documents

| Document | Content |
| --- | --- |
| [docs/design.md](docs/design.md) | Architecture, parts, test flow and limits |
| [docs/roadmap.md](docs/roadmap.md) | Phases, deliverables and exit criteria |
| [docs/upstream.md](docs/upstream.md) | How we follow EVerest releases, and the facts we rely on |
| [docs/adr/](docs/adr/README.md) | Architecture decision records |
| [docs/testing.md](docs/testing.md) | Testing policy: test levels, what a change owes, how to run them |
| [AGENTS.md](AGENTS.md) | Rules for people and coding agents who change this repository |

## Principles

1. **Spec first, EVerest second.** The OCPP specification decides what is
   correct. When the spec is silent, EVerest is the reference. EVerest
   behaviour is never a conformance claim by itself.
2. **Do not fork EVerest.** We run upstream releases without patches. Our only
   contract with EVerest is its configuration files and its MQTT interfaces.
3. **Realism over control.** When a test needs an exact frame, it belongs to
   the Octane wire tier, not here.

## Licence

[MIT](LICENSE), copyright Alexis Sánchez. By opening a pull request you
accept the [Contributor License Agreement](CLA.md). See
[ADR 0014](docs/adr/0014-licence-mit.md).

`render/templates/manager.yaml.tmpl` is derived from everest-core and keeps
its Apache-2.0 notice.
