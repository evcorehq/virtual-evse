# virtual-evse

A virtual charging station for testing OCPP central systems (CSMS). It runs
the real [EVerest](https://github.com/EVerest/everest-core) charging stack with
simulated hardware, so the OCPP traffic comes from production charger code, not
from a script.

Status: roadmap phase 3. The packages `profile`, `render`, `backend`,
`mqtt`, `carsim` and the station API `station` exist; the `vevse` binary
with its gRPC API comes next. The phase 1 spike in
[spike/](spike/README.md) runs EVerest against CitrineOS.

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
| [`backend`](backend) | Start and stop a station (docker and process backends) |
| [`mqtt`](mqtt) | The EVerest MQTT topic names, and a small MQTT 3.1.1 client (QoS 0) on the standard library |
| [`carsim`](carsim) | The commands of the simulated car: plug in, demand, pause, unplug |
| [`station`](station) | One station in physical terms: start, plug in, present a token, session events |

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
}, "/var/lib/vevse/cp001")
// files["config.yaml"] is the EVerest manager configuration,
// files["device-model.json"] the OCPP 2.0.1 settings. Write them to
// /var/lib/vevse/cp001; EVerest keeps the station's databases there.
// The folder is the path EVerest sees: under the docker backend, pass
// backend.ConfigMount ("/etc/vevse").
```

A station with EVerest installed on this host, driven through one OCPP 1.6
session:

```go
vevse, err := station.New(station.Config{
    Profile: prof, // an OCPP 1.6 profile, as above
    Dir:     "/var/lib/vevse/cp001",
    Runtime: &backend.Process{},
    Dial:    station.DialBroker(backend.BrokerAddress, "vevse-cp001"),
    Demand:  carsim.Demand{CurrentA: 16, Phases: carsim.ThreePhases},
})
// handle err
err = vevse.Start(ctx) // boots EVerest; BootNotification goes out
events, err := vevse.Events(ctx)
err = vevse.PlugIn(1)
err = vevse.PresentToken(1, station.Token{Value: "AABBCCDD", Type: station.TokenISO14443})
// events: Authorized, TransactionStarted, ChargingStarted ...
err = vevse.Unplug(1) // StopTransaction goes out
err = vevse.Stop(ctx)
```

The module uses only the standard library today. [AGENTS.md](AGENTS.md)
lists the `make` targets.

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
