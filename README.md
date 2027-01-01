# virtual-evse

A virtual charging station for testing OCPP central systems (CSMS). It runs
the real [EVerest](https://github.com/EVerest/everest-core) charging stack with
simulated hardware, so the OCPP traffic comes from production charger code, not
from a script.

- **One station or a hundred.** `vevse fleet` runs up to 100 of them, with OCPP
  1.6, 2.0.1 and 2.1 side by side.
- **Like a real car park.** Different cars and power, pauses, lost connections,
  power cuts and wrong cards, from a script or at random.
- **For people and for CI.** A command line, a terminal interface, a gRPC API,
  and a job for [GitHub Actions and GitLab CI](docs/ci.md).

**[Website and guides](https://evcorehq.github.io/virtual-evse/)**, with videos,
measurements and every command.

It works with any CSMS that speaks OCPP-J over WebSocket. CI runs it against
CitrineOS v2.1.0 and the [evcore engine](https://github.com/evcorehq/ocpp).

## Quick start

You need Docker and a CSMS. EVerest runs in a container, so this works on Linux
and on a Mac, also with Apple silicon.

1. Install `vevse`. With [Homebrew](https://brew.sh/):

   ```sh
   brew tap evcorehq/tap
   brew trust evcorehq/tap
   brew install virtual-evse
   ```

   For `apt` and `dnf`, add the
   [preview repository](https://github.com/evcorehq/packages#preview-packages) and
   install `virtual-evse`. With [Go](https://go.dev/dl/) 1.26 or later:

   ```sh
   go install github.com/evcorehq/virtual-evse/cmd/vevse@latest
   ```

   `go install` writes to `$(go env GOPATH)/bin`, or to `GOBIN` if you set it.
   That folder must be in your `PATH`.

   Then get the examples. Run all the commands below in the folder `virtual-evse`,
   in each terminal:

   ```sh
   git clone https://github.com/evcorehq/virtual-evse
   cd virtual-evse
   ```

2. Set the address of your CSMS in [examples/station.json](examples/station.json).
   `ws://host.docker.internal:9000/` is port 9000 of your own machine. On Linux
   the CSMS must then listen on all interfaces, or on the Docker bridge, and not
   only on `127.0.0.1`. Tell your CSMS about the station `cp001` and a card such
   as `AABBCCDD`.

3. Start the server, and leave it running:

   ```sh
   vevse serve --backend docker --data-dir "$HOME/vevse"
   ```

4. In a second terminal, start the station and follow its OCPP messages. The
   first start downloads the image:

   ```sh
   vevse station start --profile examples/station.json
   vevse messages --station cp001
   ```

5. When the CSMS has accepted the BootNotification, charge a car from a third
   terminal:

   ```sh
   vevse run examples/session.txt --station cp001 --id AABBCCDD --speed 10
   ```

6. When the messages show the answer to StopTransaction, stop the station:

   ```sh
   vevse station stop --station cp001
   ```

Then try three stations, one of each OCPP version. Set the address of your CSMS
in [examples/fleet.yml](examples/fleet.yml) too. `fleet list` prints the
stations and the cards that your CSMS must know. With `--output json` it also
prints the OCPP version of each station:

```sh
vevse fleet list --config examples/fleet.yml
vevse fleet run --config examples/fleet.yml
```

`vevse tui` shows the same fleet on the screen while it runs.

`vevse serve` starts the image of its own release, so a later version does not
change your tests. `vevse --version` prints the release.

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

- **CLI** (the main one): `vevse evse plug-in --station cp001 --evse 1`,
  scripts with `vevse run`. With `--output json` and exit codes, other programs
  and [AI agents](website/docs/guides/ai-agents.md) can use it too.
- **TUI** for interactive work in a terminal. It has the same operations as the
  CLI ([ADR 0024](docs/adr/0024-same-operations-in-tui-and-cli.md)). Only
  `vevse fleet run` also stops the fleet at its end: in the TUI you do that. Built
  with the [Charm](https://github.com/charmbracelet) libraries.
- **Native or Docker**: the binary on the host, or the
  `ghcr.io/evcorehq/virtual-evse` image with EVerest inside.
- **CI**: a job for GitHub Actions and one for GitLab CI
  ([docs/ci.md](docs/ci.md)).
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
| [`backend`](backend) | Start and stop EVerest on this host |
| [`container`](container) | One station in a container of its own, with the methods of `station` |
| [`mqtt`](mqtt) | The EVerest MQTT topic names, and a small MQTT 3.1.1 client (QoS 0) on the standard library |
| [`carsim`](carsim) | The commands of the simulated car: plug in, demand, pause, unplug |
| [`station`](station) | One station in physical terms: start, plug in, present a token, session events |
| [`fleet`](fleet) | Runs up to 100 stations with one script, and counts their sessions |
| [`machine`](machine) | Reads how busy the machine is, and how many more stations it can take |
| [`chance`](chance) | Draws the random events of a fleet from a seed |
| [`script`](script) | Reads and runs scripts: one action of the driver or the car per line |
| [`pace`](pace) | A clock for the waits of a script, at 1x to 10x |
| [`server`](server) | The station API over gRPC, on top of `station` |
| [`vevseapi`](vevseapi) | Go code generated from [`proto/vevse/v1/station.proto`](proto/vevse/v1/station.proto), the gRPC contract |
| [`cmd/vevse`](cmd/vevse) | The `vevse` command: `serve` and its clients |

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
// files["device-model.json"] the OCPP 2.0.1 settings; the backend makes
// EVerest's component config folder from them. Write them to
// /var/lib/vevse/cp001; EVerest keeps the station's databases there.
// The folder is the path EVerest sees.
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

The same session with the `vevse` command, on a host with EVerest
installed (the server and the client can also run in different places):

```sh
vevse serve --data-dir /var/lib/vevse &
vevse station start --profile examples/station.json
vevse events --station cp001 &
vevse evse plug-in --station cp001 --evse 1
vevse token present --station cp001 --evse 1 --id AABBCCDD
vevse evse unplug --station cp001 --evse 1
vevse station stop --station cp001
```

`vevse serve` listens on 127.0.0.1:50051. The API has no TLS and no
authentication, so a `--grpc` address off the loopback exposes the
station controls, and the password and the private key of each station, in
plain text.
Each station runs in `<data-dir>/<station id>`; `serve` refuses the
station ids `.` and `..`.

When the CSMS sends a `Reset`, the station boots again by itself. No car is
plugged in afterwards, and `vevse events` ends, as after `vevse station reboot`.

You can change the profile, or add `--relay`, between two starts of a station.
When an OCPP setting of the profile changes, such as the address or the
password, or its current or phases, the station forgets what the CSMS
configured. `--relay` does not do that.

### Types of charger

`--charger` makes the station one of these types, in place of the hardware and
the model in the profile
([ADR 0027](docs/adr/0027-types-of-charger.md)):

```sh
vevse charger list
vevse station start --profile examples/station.json --charger home-7kw --current 32
```

| Type | EVSEs | Connector | Current, phases | Power | What |
| --- | --- | --- | --- | --- | --- |
| `home-7kw` | 1 | Type 2 cable | 32 A, 1 | 7.4 kW | Wall box at home |
| `home-11kw` | 1 | Type 2 cable | 16 A, 3 | 11 kW | Wall box at home |
| `home-type1-11kw` | 1 | Type 1 cable | 48 A, 1 | 11 kW | Wall box at home, SAE J1772 |
| `street-4kw` | 1 | Type 2 socket | 16 A, 1 | 3.7 kW | Lamp post |
| `work-11kw` | 2 | Type 2 sockets | 16 A, 3 | 11 kW | Workplace post |
| `public-22kw` | 2 | Type 2 sockets | 32 A, 3 | 22 kW | Public post |
| `depot-22kw` | 4 | Type 2 cables | 32 A, 3 | 22 kW | Depot of a vehicle fleet |
| `fast-43kw` | 1 | Type 2 cable | 63 A, 3 | 43 kW | Fast AC charger |

The power is that of each EVSE. The car decides how much of it to take: 16 A,
or `--current`. `vevse fleet run` takes `--charger` too, and gives each station one
EVSE.

The DC types have CCS2 cables, and the car talks to the charger over DIN SPEC
70121 or ISO 15118-2 ([ADR 0028](docs/adr/0028-dc-charging.md)):

| Type | EVSEs | Power | What |
| --- | --- | --- | --- |
| `fast-50kw` | 1 | 50 kW | Fast charger |
| `fast-150kw` | 2 | 150 kW | Fast charger at a road |
| `ultra-350kw` | 2 | 350 kW | Ultra-fast charger at a motorway |
| `depot-dc-100kw` | 2 | 100 kW | Depot of vans or buses |

There the car always takes all the power, so `--current` does not change it. DC
needs a Linux kernel with IPv6. A container that you start yourself needs
`docker run --cap-add NET_ADMIN`.

### Scripts

`vevse run` runs a script on a started station: one action per line, in
the words of the CLI.

```text
# session.txt
plug-in
wait 30s
token
wait-for ChargingStarted 60s
wait 9m
unplug
```

```sh
vevse run session.txt --station cp001 --id AABBCCDD --speed 10
```

| Action | Effect |
| --- | --- |
| `plug-in`, `unplug` | The car connects or leaves |
| `token [ID [TYPE]]` | The driver shows the card of `--id`, or the given one. TYPE is a token type of EVerest, `ISO14443` by default |
| `demand 16 3` | The car draws 16 A on 3 phases |
| `pause`, `resume` | The car stops or goes on charging, still plugged in |
| `car-fault` | The car leaks current to earth, and the station reports an error until the car leaves |
| `reboot` | The station loses power and boots again. The car is gone afterwards |
| `fault lock-stuck`, `clear-fault` | The station gets a fault, or has none any more. `vevse fault kinds` prints the names |
| `network-degrade delay=2s` | The connection gets bad: `delay=2s`, `rate=500` (bytes per second), `break-every=30s`, `silent`, or several of them. It needs `--relay` too |
| `network-down`, `network-up` | The connection to the CSMS breaks, or comes back. The station needs `vevse station start --relay`, or a fleet |
| `wait 30s` | Waits. The speed shortens it |
| `wait-for EVENT 60s` | Waits for a session event of `vevse events`, for at most this real time |

`--speed` takes 1 to 10 and shortens only `wait`. EVerest and the CSMS keep
real time, so at 10x this session lasts about 1 minute and delivers about a
tenth of the energy. The script stops at the first action that fails, and
`vevse` then exits with 1. A script holds no verdict on OCPP rules: test
cases belong in Octane ([ADR 0008](docs/adr/0008-octane-integration.md)).

`vevse messages --station cp001` prints the OCPP messages of the station.

### Many stations at once

The process backend runs one station at a time. With `--backend docker`
each station runs in a container of its own, so one server runs many
([ADR 0015](docs/adr/0015-fleets.md)). It needs Docker, and no EVerest on
the host:

```sh
vevse serve --backend docker --data-dir "$HOME/vevse" &
vevse station start --profile cp001.json
vevse station start --profile cp002.json
```

[examples/station.json](examples/station.json) is a profile to start from: copy
it, and give each station its own `stationId`.

- The station commands are the same as above.
- `--image` names the virtual-evse image. The default is the image of the same
  release, such as `ghcr.io/evcorehq/virtual-evse:0.6.0`. A `vevse` that is not
  a release takes `:main`, which CI builds from `main`.
- In a container, `localhost` is the container itself. For a CSMS on this
  machine, write `ws://host.docker.internal:9000/` in the profile. `serve`
  refuses a loopback address (InvalidArgument). On Linux the CSMS must
  also listen on the Docker bridge, not only on 127.0.0.1.
- `serve` removes its containers when it stops. After a crash, the next
  `serve` with the same `--data-dir` removes them, so give each server a
  folder of its own.

### Fleets

`vevse fleet` runs up to 100 stations with one profile and one script. It
needs `vevse serve --backend docker`, and about 100 MB of memory per station.

```sh
vevse fleet list --profile fleet.json --count 100   # what the CSMS must know
vevse fleet run --profile fleet.json --count 100 --script session.txt --sessions 5 --speed 10
```

Without `--count` the fleet has the safe number of stations for your machine
([below](#safe-number-of-stations)).

`fleet.json` is a profile like [examples/station.json](examples/station.json),
with `"stationId": "cp"`. The `stationId` of the profile is the start of each
identity: `cp` gives `cp001` to `cp100`. Their cards are `EC000001` to
`EC000064`. A fleet needs one EVSE per station.

With security profile 3 each station gets a client certificate of its own from
the CA of `--station-ca` and `--station-ca-key`
([ADR 0023](docs/adr/0023-certificates-of-a-station.md)). `vevse ca create`
makes such a CA. Or the CSMS signs it:
`--enrol http://localhost:8100` lets an Octane adapter register the stations and
ask for that ([ADR 0026](docs/adr/0026-the-csms-signs-the-certificates.md)).

`--ocpp` runs several OCPP versions in one fleet
([ADR 0017](docs/adr/0017-fleets-of-several-versions.md)):

```sh
vevse fleet run --profile fleet.json --count 30 --ocpp 1.6,2.0.1,2.1 --script session.txt
```

- The stations take the versions in sequence: `cp001` speaks 1.6, `cp002`
  2.0.1, `cp003` 2.1, `cp004` 1.6 again. Without `--ocpp` they speak the
  version of the profile.
- `1.6,1.6,2.1` gives OCPP 1.6 twice the stations of 2.1.
- `--ocpp-random` gives each station one of the versions at random instead. A
  small fleet can then miss one. `--seed 42` repeats the draw.
- `fleet list` takes the same flags, and its JSON output has the version of
  each station. With `--ocpp-random` it needs `--seed`: give `fleet run` the
  same one.
- `fleet status` and the summary count the sessions and the answers of the CSMS
  per version.

The stations connect to the `csmsUrl` of the profile. `--csms-url` replaces it:

| Value | Effect |
| --- | --- |
| `--csms-url ws://csms:9000/` | One address for all stations |
| `--csms-url 1.6=ws://old:9000/,2.1=ws://new:9000/` | One address per version. A version that is not in the list takes the address of the profile |

#### Cars

With one script every car is the same. `--cars` takes a file with several cars
in place of `--script`, and each session draws one of them
([ADR 0019](docs/adr/0019-cars-of-a-fleet.md)):

```yaml
# cars.yml
- name: commuter
  share: 70%
  script:
    - demand 16 3 # 11 kW
    - plug-in
    - token
    - wait 60m
    - demand 6 3 # nearly full: 4.1 kW
    - wait 20m
    - unplug
- name: plug-in-hybrid
  share: 30%
  script:
    - demand 16 1 # 3.7 kW on one phase
    - plug-in
    - token
    - wait 30m
    - network-down
    - wait 2m
    - unplug # it leaves while the station is offline
    - network-up
    - wait 1m
```

```sh
vevse fleet run --profile fleet.json --count 30 --cars cars.yml --sessions 5 --speed 10
```

- `share` is the chance that a session has this car. The shares add up to 100 %.
- `script` holds the steps, or the path of a script file. A path starts at the
  folder of the cars file.
- A car without a `demand` before `plug-in` draws the `--current` and `--phases`
  of the fleet, not the power of the car before it.
- `--seed 42` repeats the same cars.
- `fleet status` shows the car of each station, and the summary counts the
  sessions per car.
- [rig/cars.yml](rig/cars.yml) has four cars to start from.

#### Config file

A YAML file can hold the options, so the command stays short
([ADR 0018](docs/adr/0018-config-file-of-a-fleet.md)):

```yaml
# fleet.yml
profile:
  stationId: cp
  evses: 1
  connectorType: cType2
  maxCurrentA: 32
  vendor: evcore
  model: virtual-evse
  firmwareVersion: 0.1
ocpp: [1.6, 2.0.1, 2.1]
csms-url:
  1.6: ws://csms.example:9016/
  2.0.1: ws://csms.example:9201/
  2.1: ws://csms.example:9021/
count: 30
script:
  - plug-in
  - token
  - wait 10m
  - unplug
sessions: 5
speed: 10
```

```sh
vevse fleet list --config fleet.yml
vevse fleet run --config fleet.yml
vevse fleet run -f fleet.yml --count 3   # the command line wins
```

- Every flag of `fleet run` is a key of the file, without the `--`.
- `profile`, `script`, `cars` and `random` hold a path, or the content itself.
  `csms-root-ca`, `station-ca` and `station-ca-key` hold a path. A path starts at
  the folder of the file.
- An unknown key is an error, so a typing mistake does not go unseen.
- `fleet start`, `fleet list` and `vevse tui` take the same file.

The evcore engine refuses a station that it does not know. With
[`tcsms`](https://github.com/evcorehq/tcsms), its program
`tcsms-load` creates all of them from the output of `fleet list`:

```sh
vevse fleet list --profile fleet.json --count 100 --output json | tcsms-load
```

`fleet run` waits for the end, prints a summary, and exits with 1 when a
session or a station failed, or when the machine was too busy for a station.
To work with a fleet while it runs, start it
with `fleet start` instead:

| Command | Effect |
| --- | --- |
| `vevse fleet start` | Starts the fleet and returns. Without `--script` or `--cars` the stations stay idle; without `--sessions` the script repeats until `fleet stop` |
| `vevse fleet status` | Prints every station and the summary |
| `vevse fleet do ACTION --station cp001,cp002` | Does one action of a script by hand, or on every station with `--all` |
| `vevse fleet machine` | Prints the load of the machine and its safe number of stations |
| `vevse fleet speed 5` | Changes the speed of the scripts |
| `vevse fleet stop` | Stops the stations and prints the summary |

- `--ramp 60s` spreads the start of the stations over that time.
- A session is completed when the CSMS accepted the start of the transaction
  and answered its end. These are StartTransaction and StopTransaction in OCPP
  1.6, and the TransactionEvents Started and Ended in 2.0.1 and 2.1. A session
  is failed when a step fails, when the CSMS refuses the card, or when one of
  these messages is missing 60 s after the script. The station then unplugs
  and goes on with the next session.
- After an action by hand the script goes on. A later step that makes no
  sense, such as `unplug` without a car, is skipped. A `reboot` ends the
  session, which counts as ended by an event.
- The summary shows how fast the CSMS answered each kind of request, as the
  stations saw it.
- Each fleet has new stations, in `<data-dir>/fleet-<time>`. They send a
  meter value every 60 s, unless the profile has a `meterInterval`.

`--random events.txt` adds random events. Each line gives the chance of one
event per charging session:

```text
5%   unplug-early
2.5% car-fault
```

| Event | What happens | The session |
| --- | --- | --- |
| `wrong-card` | The driver shows the unknown card `DEADBEEF`, and the right one 5 s later | Goes on |
| `car-pause` | The car stops charging for 1 minute | Goes on |
| `network-loss` | The connection to the CSMS breaks for 30 s | Goes on |
| `unplug-early` | The car leaves | Ends |
| `car-fault` | The car leaks current to earth, and leaves 10 s later | Ends |
| `reboot` | The station loses power and boots again | Ends |

- Apart from `wrong-card`, an event happens at a random moment of the
  charge. `--speed` shortens these times too.
- `car-pause` and `network-loss` end earlier when the next event comes.
- An event that ends the session is the last one of that session. The
  session counts as ended by an event, not as failed.
- `--seed 42` repeats the same events for the same script and events file.
  Without it, `fleet status` and the summary show the seed that was chosen.
  The seed fixes the events and their moments. It does not fix the answers
  of the CSMS.

### Safe number of stations

The server reads the CPU load and the free memory of the machine that runs the
containers:

```console
$ vevse fleet machine
machine: 4 CPUs at 7%, 14.8 of 15.7 GB memory free
safe number of stations: 74
```

- The safe number counts 20 stations per idle CPU and 100 MB of memory per
  station. 1 GB, or 10 % of the memory when that is more, stays free. A CSMS
  on the same machine needs a part of the CPUs too.
- `--count 0`, the default, takes the safe number. The server refuses more,
  unless you add `--force`.
- While the fleet runs, the server looks every 5 s. When the CPUs are 90 %
  busy, or less than 10 % of the memory is free, no station starts.
- When that lasts 15 s with no station starting, the stations that still wait
  never start. After that, one station stops every 15 s until the load drops:
  first those that have failed, then those that are done, then the newest one.
  With less than 5 % of the memory free this goes on every 5 s, without the
  wait. The last station that works stays.
- A stopped station has the state `stopped` with the reason. The session it
  ran counts neither as completed nor as failed.
- With Docker Desktop the machine is its virtual machine: the limits are the
  CPUs and the memory that you gave it. The load of macOS or Windows itself
  does not show.

### Terminal interface

`vevse tui` does all of this in the terminal. It is a client of
`vevse serve`, as every other command:

```sh
vevse serve --backend docker --data-dir "$HOME/vevse" &
vevse tui --profile fleet.json --count 20 --script session.txt --speed 10
```

The flags fill the form that starts a fleet, which `n` opens. `s` starts a
single station. The screen
works as in lazygit: the panels on the left choose what the main panel on the
right shows.

| Panel | Shows | The main panel shows |
| --- | --- | --- |
| `1` Fleet | The sessions and their progress | How the CSMS answers |
| `2` Stations | Every station with its state | The selected station and its live OCPP messages |
| `3` Events | The random events | The station of the selected event |

The arrows, the keys of vim and the mouse all work:

| Key | Effect |
| --- | --- |
| `j` `k`, `g` `G`, `ctrl+d` `ctrl+u` | Moves one row, to the ends, or half a page |
| `h` `l`, `tab`, `0` to `3` | Goes to another panel |
| `enter`, `esc` | Goes to the main panel, or back |
| `/`, `z` | Filters the stations by identity, state or OCPP version, or zooms the panel |
| `space`, `a` | Marks a station, or all that pass the filter |
| `A` | Opens the list of what can happen at a charger, next to its OCPP messages |
| `p`, `t`, `u`, `f`, `r` | Plug in, show the card, unplug, car fault, reboot |
| `n`, `N` | Cuts the network, or brings it back |
| `:` | Any other action of a script, such as `demand 10 1`. `tab` completes it |
| `s`, `d` | Starts a single station, or stops the selected one |
| `e`, `R` | Goes to the next EVSE of a single station, or runs a script on it |
| `w` | Shows the session events in place of the OCPP messages |
| `F`, `c` | Starts a fleet beside single stations, or shows its summary |
| `i`, `m` | Shows the stations and cards for the CSMS, or the load of the machine |
| `C` | Writes a test CA for the certificates of a fleet |
| `+`, `-`, `S` | Changes the speed of the scripts, or stops the fleet |
| `?` or `x`, `q` | Opens the menu with every key, or quits |

- A click selects a panel, a row or a line of the menu. A second click on a
  row opens it, and the wheel scrolls. To select text, hold `shift` (`option`
  in iTerm2).
- In the list of actions, enter or a click does one, and `space` picks several that
  enter then does in their order. The list shows the faults that the station has
  and how its network is. `vevse tui --card expired=04A1B2C3` adds a card with
  a name. Network actions need a station with `--relay`.
- An action is for the marked stations, or for the selected one. A
  reboot, and any action on all stations, asks first.
- The fleet belongs to the server. It goes on after you quit, and another
  `vevse tui` or `vevse fleet status` shows it again.
- The messages show the payload alone. `vevse messages` prints them whole.

[AGENTS.md](AGENTS.md) lists the `make` targets.

## Dependencies

Every package uses only the standard library, except these:

| Module | Used by | Reason |
| --- | --- | --- |
| `google.golang.org/grpc` | `vevseapi`, `server`, `container`, `internal/remote`, `internal/tui`, `cmd/vevse` | The gRPC API is the contract with Octane ([ADR 0008](docs/adr/0008-octane-integration.md)) |
| `google.golang.org/protobuf` | `vevseapi`, `server`, `container`, `internal/remote`, `internal/tui`, `cmd/vevse` | The runtime of the generated code |
| `github.com/spf13/cobra` | `cmd/vevse` | The CLI, as in Octane ([ADR 0013](docs/adr/0013-user-surfaces.md)) |
| `github.com/spf13/pflag` | `cmd/vevse` | The flags of cobra, which `vevse tui` shows as a form |
| `charm.land/fang/v2` | `cmd/vevse` | Styles the help and the errors of the CLI, and adds `vevse man` ([ADR 0013](docs/adr/0013-user-surfaces.md)) |
| `charm.land/bubbletea/v2`, `charm.land/bubbles/v2`, `charm.land/huh/v2`, `charm.land/lipgloss/v2` | `internal/tui`, `cmd/vevse` | The terminal interface, as in tcsms ([ADR 0013](docs/adr/0013-user-surfaces.md)) |
| `go.yaml.in/yaml/v3` | `cmd/vevse` | Reads the config file of a fleet ([ADR 0018](docs/adr/0018-config-file-of-a-fleet.md)) |
| `github.com/evcorehq/ocpp16j` | `internal/ocpplog` | Reads the OCPP-J messages of a station ([ADR 0003](docs/adr/0003-go.md)) |
| `github.com/evcorehq/ocpp16messages` | `internal/ocpplog` | Decodes the CSMS confirmations of the 1.6 session |
| `github.com/evcorehq/ocpp201j` | `internal/ocpplog` | Reads the OCPP-J frames of an OCPP 2.0.1 station ([ADR 0003](docs/adr/0003-go.md)) |
| `github.com/evcorehq/ocpp201messages` | `internal/ocpplog` | Decodes the messages of the 2.0.1 session |
| `github.com/evcorehq/ocpp201types` | `internal/ocpplog` | The 2.0.1 event types the session checks |
| `github.com/evcorehq/ocpp21j` | `internal/ocpplog` | Reads the OCPP-J frames of an OCPP 2.1 station ([ADR 0003](docs/adr/0003-go.md)) |
| `github.com/evcorehq/ocpp21messages` | `internal/ocpplog` | Decodes the messages of the 2.1 session |
| `github.com/evcorehq/ocpp21types` | `internal/ocpplog` | The 2.1 status values and event types the session checks |

## Image

[image/Dockerfile](image/Dockerfile) builds the virtual-evse image
([ADR 0004](docs/adr/0004-everest-image.md)): EVerest built from the
everest-core release tag with the upstream build kit and no patches, and the
Mosquitto broker. Only the EVerest modules that the rendered configuration
uses are built. It also holds the `vevse` command, and its default command
is `vevse serve` (process backend) on port 50051 with one folder per
station in `/var/lib/vevse`.

```sh
docker build -f image/Dockerfile -t virtual-evse:dev .
image/check.sh virtual-evse:dev
docker run -d --name vevse -p 127.0.0.1:50051:50051 virtual-evse:dev
vevse station start --profile cp001.json        # native CLI, server in the container
docker exec vevse vevse events --station cp001  # CLI inside the container
```

Publish the port on the loopback only: the API has no TLS and no
authentication. EVerest writes every OCPP message of a station to
`<data-dir>/<station id>/ocpp-logs/` (`render.OCPPLogDir`); mount a host
folder on `/var/lib/vevse` to keep them.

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
| [Website](https://evcorehq.github.io/virtual-evse/) | Guides, videos and reference. Its source is in [website/](website/README.md) |
| [docs/ci.md](docs/ci.md) | How to test a CSMS in GitHub Actions and GitLab CI |
| [examples/](examples/README.md) | A station, a script, a fleet and the CI files |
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
