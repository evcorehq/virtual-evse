# Changelog

All notable changes to this project are listed in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
with the section names of Conventional Changelog. The project follows
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### BREAKING CHANGES

- `profile.Profile` has a new field `Phases`. Zero stands for three phases, as
  before.
- A new `maxCurrentA` now makes a station forget what the CSMS configured, as an
  OCPP setting does. The first start after the upgrade does so too, for every
  single station. The transactions, the charging profiles and the local
  authorization list stay.

### Features

- `--charger` starts a station or a fleet as one of eight types of charger:
  `home-7kw`, `home-11kw`, `home-type1-11kw`, `street-4kw`, `work-11kw`,
  `public-22kw`, `depot-22kw` and `fast-43kw`. It takes the place of the hardware
  and the model in the profile. `vevse charger list` prints them, and the forms of
  `vevse tui` let you select one with the arrow keys. The new package `charger`
  has the list.
- `phases` in the profile makes a station with one phase. A car that can use three
  then draws from one, and `ChargingStation.SupplyPhases` says 1 with OCPP 2.0.1
  and 2.1.
- DC charging, with a car that talks DIN SPEC 70121 or ISO 15118-2 to the charger.
  Four types of charger have it: `fast-50kw`, `fast-150kw`, `ultra-350kw` and
  `depot-dc-100kw`. `dcPowerW` and `dcVoltageV` in the profile make one of your own.
  A container that you start yourself needs `--cap-add NET_ADMIN`.

- A release has `vevse` as `.deb` and `.rpm` packages and as archives for Linux and
  macOS, with signed checksums. The packages also come from the
  [repositories of evcorehq](https://github.com/evcorehq/packages), and the
  Homebrew formula `virtual-evse` from
  [its tap](https://github.com/evcorehq/homebrew-tap).

### Bug Fixes

- A station with a `maxCurrentA` above 32 gave a car no more than 32 A. It now
  gives the current of the profile, up to the 80 A that a control pilot can
  offer.
- `EVSE.Power` of OCPP 2.0.1 and 2.1 had a `maxLimit` of 22 kW for every station.
  It now follows `maxCurrentA`.

### Documentation

- The testing guide names PostgreSQL 16, the oldest version that EVCore supports,
  in place of 19.

## [v0.6.0] - 2026-12-31

`vevse tui` does everything that the commands do, and has a list of what can
happen at a charger. A CSMS can sign the certificates of a fleet.

### BREAKING CHANGES

- `profile.Profile` has new fields `OrganizationName` and `CountryName`,
  `fleet.Plan` has `Enrolment` and `fleet.Config` has `Operator`.
- `vevseapi.StationServiceClient` and `StationServiceServer` have the new methods
  `ListStations`, `RaiseFault`, `ClearFault`, `ListFaults`, `DegradeNetwork` and
  `GetNetwork`, so other implementations must add them.
- `script.Station` and `server.Station` have new methods for faults and the
  network, and `server.Station` has `HasEnded`, so other implementations must
  add them.

### Features

- `vevse fleet run --enrol http://localhost:8100` gets the stations their
  certificates for security profile 3 without a step per station. An Octane
  adapter registers each station, and the CSMS signs its certificate over OCPP and
  moves it to profile 3. `--enrol-csms-url` is for a CSMS with another address for
  profile 2.
- `vevse ca create --organization NAME` makes a test CA for `--station-ca`, for a
  CSMS that does not sign certificates itself.
- The profile of a station can have the names for its certificate requests:
  `organizationName` and `countryName`. A CSMS that asks for a new
  certificate (use case A02) needs them. Without them a station of OCPP 1.6 names
  an operator that is not yours, and one of 2.0.1 or 2.1 rejects the request.
- `vevse tui` does everything that the commands do. It starts, drives and stops
  single stations (`s`, `d`), chooses the EVSE (`e`), runs a script on one station
  (`R`), and shows the session events (`w`), the stations and cards for the CSMS
  (`i`), the load of the machine (`m`) and the summary of the fleet (`c`). `C`
  makes a test CA.
- A config file fills the form of a new fleet in `vevse tui`.
- `A` in `vevse tui` opens a list of what can happen at a charger, next to its
  OCPP messages: start and stop a session, leave the cable in, a stuck cable, the
  same card again, another card, a crash, 26 faults and a bad network. Enter or a
  click does one, and `space` picks several. `--card expired=04A1B2C3` adds a card
  with a name.
- `vevse fault raise`, `clear`, `list` and `kinds`, the script actions `fault`
  and `clear-fault`, and the calls `RaiseFault`, `ClearFault` and `ListFaults`
  break the hardware of a station: an emergency stop, a connector lock, a cut
  cable, a hot cable and more. The new package `fault` has their names.
- `vevse network degrade` and the script action `network-degrade` make the
  connection slow, limited or silent, or break it again and again. `vevse network
  status` prints how it is.
- `vevse station list` and the call `ListStations` give every station of the
  server, with its state. The state is `stopped` when EVerest ended by itself
  and did not come back.
- The script action `token` takes a token type: `token 0A1B MacAddress`.

### Bug Fixes

- `vevse station stop` works on a station that ended by itself and did not come
  back. Before, the server kept it, and refused a new start of that identity.

## [v0.5.0] - 2026-12-31

Stations connect with TLS and a CA of your own, and come back after a Reset from
the CSMS.

### BREAKING CHANGES

- `profile.Profile` and `fleet.Plan` have new fields for certificates. Security
  profile 3 needs them.
- Each station has its own certificates in its folder. Roots in the certificate
  folder of the EVerest installation have no effect any more: use
  `csms_root_ca`.

### Features

- `backend.Station` has `OnExit`, which tells that EVerest ended without a stop.
- `vevse network` and the relay work with `wss://`, so with every security
  profile. The station checks the certificate of the CSMS itself
  ([ADR 0022](docs/adr/0022-network-cut-with-tls.md)).
- Security profiles 2 and 3 work with a CA of your own: `csms_root_ca`,
  `certificate` and `certificate_key` in the profile, or `--csms-root-ca`,
  `--certificate` and `--certificate-key` of `vevse station start`
  ([ADR 0023](docs/adr/0023-certificates-of-a-station.md)).
- Fleets take security profiles 2 and 3. For profile 3 the fleet issues a client
  certificate for each station from the CA of `--station-ca` and
  `--station-ca-key`.

### Bug Fixes

- A station boots again after a Reset from the CSMS, as OCPP wants. Before, it
  stayed off until `vevse station reboot`. The same happens when EVerest ends for
  another reason.
- After a Reset, the BootNotification of OCPP 2.0.1 and 2.1 has the reason
  `RemoteReset` or `ScheduledReset`, not `PowerUp`.
- An Immediate Reset during a transaction ends it before the boot, with the
  reason `ImmediateReset` (OCPP 2.0.1 and 2.1). Before, the end came after the
  boot, with `PowerLoss`.
- A Reset of one EVSE is `Rejected` (OCPP 2.0.1 and 2.1), because EVerest cannot
  do it. Before, the station accepted it and did nothing.
- A changed profile applies at the next start, also in the folder of an earlier
  start: a new `csmsUrl` for every OCPP version, and every OCPP setting for 1.6.
  The station then forgets what the CSMS configured. That happens once for every
  station with the first start of this version.
- `--relay` can change between two starts, and the station keeps what the CSMS
  configured. Before, `vevse network down` then cut nothing, or the station
  stayed offline.
- `vevse network down` also cuts the connection after the CSMS gave the station
  another address. It cut nothing before.
- An OCPP 1.6 station can go from security profile 1 to 2. It accepted
  `ChangeConfiguration` and then went back to 1.
- `vevse serve` removes its containers also when a signal ends it right after its
  start. Before, it could end with exit code 1 and leave them.

### Documentation

- A website with guides, recordings, charts of measured runs and a reference of
  every command: <https://evcorehq.github.io/virtual-evse/>. Its source is in
  `website/`, and the workflow `docs.yml` publishes it.
- The website shows each operation of the TUI with its command, and has a guide
  for AI agents and other programs.
- `examples/car-park.yml` is a fleet of twelve stations with four cars and random
  events.
- `CONTRIBUTING.md` says when the module path needs the major version, such as
  `/v2`.

### Build System

- CI keeps the Go modules and the compiled code between runs, and skips its jobs
  on `main` when a pull request passed with the same files.
- `govulncheck` runs in the Test job of a pull request. The Security workflow
  runs every Sunday only.
- `scripts/release.sh` does not fuzz again: Full tests did it for the same files.
- `scripts/release.sh` also stops for an untracked file, and removes the local
  tag when a hook or a rule declines it at every push address of origin, so the
  release can run again.
- `make api-diff`, the check for a breaking change in CI and the annotations of
  CI handle a base without a `go.mod`, a long list of commits and a file name
  with a comma.
- `git` keeps the line ends of the EVerest template on Windows. A `vevse` built
  from a clone there wrote its configuration with other line ends.
- CI shows the last diagnostic of a tool also when its output has no line break
  at the end.
- By default, `make test-fuzz` runs each target for a number of inputs, not for
  a time. With a time, Go can fail when no input failed.

## [v0.4.0] - 2026-12-30

A second code audit fixed what the server, the fleets, the command line and the
fleet screen do when something fails.

### BREAKING CHANGES

- A station profile needs a firmware version, for every OCPP version. It is
  optional in OCPP, but EVerest does not take an empty one. OCPP 1.6 allows
  only printable ASCII characters in the vendor, the model and the firmware
  version.
- A station has at most 100 EVSEs. This is a limit of virtual-evse, not of
  OCPP. A current that is infinite for all EVSEs together is refused.
- The address of the CSMS has no user, no space and a port of 1 to 65535. Its
  scheme is `ws` or `wss` in lowercase, as EVerest needs it. RFC 6455 has no
  user in such an address either.

### Bug Fixes

- The files of EVerest have a password only with security profiles 1 and 2. A
  short one stopped a station with security profile 0 or 3.
- A station in a container whose reboot ends with `Aborted` can start again.
  Before, the server kept it until a client stopped it.
- The fleet screen keeps the selected station while its state changes and a
  filter is on. Before, the next action went to another station.
- The fleet screen takes no action while the terminal is too small to show it.
- A question on the fleet screen closes when another fleet starts.
- A long station identity no longer breaks the lines of the fleet screen, and
  zoom keeps the place in the messages.
- A mark while another panel is zoomed goes on to the station below, and three
  quick presses of `+` make the fleet three steps faster.
- A client that watches the messages of a station keeps one log open, not one
  for each reboot. A long run could reach the limit of open files.
- The relay lets go of the CSMS when a station goes away, and when the CSMS
  refuses the handshake. Before, a CSMS that did not react kept a connection
  for each reconnect of the station.
- `mqtt`: a client notices a broker that hangs, within `KeepAlive`, also when
  the broker does not read.
- `mqtt`: a `Subscribe` that fails does not block the client when many messages
  came for it.
- `mqtt`: any lost connection is an `ErrClosed`, as documented. Before, a reset
  and an end inside a packet were not.
- `mqtt`: a client refuses a packet over 1 MiB, and `Match` follows MQTT 3.1.1
  for topics that start with `$`.
- `vevse run` stops at once when it is cancelled. Before, it went on with the
  steps that do not wait, and could end with exit code 0.
- A `wait-for` step fails at once with "the station sends no events any more"
  when the station stops. Before, it waited for its full time.
- A script with a line above 64 KiB gives an error with the line number.
- `station`: a `SetDemand` that fails does not change the demand of the next
  car.
- `station`: parallel calls of `Start`, `Reboot` and `Stop` never run two
  EVerests in one folder.
- `vevse fleet run` with an empty `--script` and no cars is a wrong command
  line. Before, it never ended.
- A wrong subcommand, such as `vevse fleet stpo`, ends with exit code 2. Before,
  `vevse` printed the help and ended with 0.
- `vevse serve` stops its stations when its terminal closes, and has time to
  remove its containers also when a station does not stop.
- `vevse serve` follows `--output json`.
- `vevse fleet list` refuses an identity that the server refuses, and takes
  `count: 0`, as `fleet run` does.
- `vevse fleet run` reports once that another client has stopped the fleet.
- A station in a container can start again when an earlier start failed and
  docker could not remove its container. Before, its name stayed in use until
  `vevse serve` started again.
- `vevse serve` finds the containers of an earlier run also when `--data-dir`
  was written in another way, for example with a slash at the end.
- A failed start of the container that reads the load of the machine leaves no
  container behind.
- A docker command that runs out of time says so, and does not wait for the
  children of a docker script. Before, the error was `signal: killed`.
- `localhost.` with a dot at the end is refused as the address of the CSMS of a
  station in a container, like `localhost`.
- `rig/session.sh` no longer passes on the logs of a run before in the same
  folder, and stops the target also when `vevse serve` ends with an error.
- `rig/fleet.sh` looks for containers that are left also when it has no usage
  samples.
- The job that publishes the image fails when `git ls-remote` fails. Before, the
  tag `latest` stayed behind and the job was green.
- The commands in the README, `docs/design.md` and `docs/ci.md` work as
  written.
- A late `StopFleet` leaves the stations of the next fleet alone.
- A random event also ends the session when the charge is short. Before,
  `car-fault` counted as completed when the script unplugged the car within
  10 s, and a `car-pause` or `network-loss` moved the next event past the end.
  Now they end when the next event comes.
- On a busy machine the fleet does not stop stations that had stopped by
  themselves. Before, each of them cost a turn.
- A station of a fleet that stops before its first BootNotification is
  accepted fails with "the station stopped", not with the CSMS as the reason.
- The log of the fleet has the reason when the network of a station does not
  come back after the end of a session. It has no failed reboot any more when
  the fleet stops during one.
- `fleet`: the stations do not fail when the context of `Run` has a deadline.
- After a `StopFleet` that failed, a client can try again. Before, the server
  had no fleet any more, but kept the stations that still ran.
- `StopFleet` waits for a station that reboots. Before, the next fleet could
  not start a station with that identity.
- The server forgets a station of a fleet that does not come back from a
  reboot, as `RebootStation` does. Before, nobody could stop or start it.
- `StartFleet` answers `AlreadyExists` when a fleet runs, also when the
  machine has no room for another station.
- A call that runs out of time or is cancelled ends with `DeadlineExceeded`
  or `Canceled`, not with `Internal`.
- The fleet screen also sees that a station has a new history when its first
  message has no time.
- The Home key keeps the fleet screen at the first message while the messages
  of a station come in again.

### Build System

- `make test-fuzz` fails when `go list` fails, for example on a broken package
  clause. Before, it ran no fuzz target and passed.

## [v0.3.0] - 2026-12-29

A code audit made fleets, containers and the command line more reliable.

### BREAKING CHANGES

- The container of a station with a character that Docker does not allow has a
  dot and a checksum in its name: `cp+1` runs in `vevse.cp-1-7b8812f2`.
  Before, `cp+1` and `cp-1` had the same name. Other names stay as they were.
- `vevse` ends with exit code 1 when a right command fails on this host, for
  example when `vevse serve` cannot use its address. That was 2, which is only
  for a wrong command line now.
- Every command refuses an `--output` that is not `text` or `json`.
- `profile`: `Validate` refuses a `Vendor` or `Model` above 20 bytes, a
  `FirmwareVersion` above 50, a `CSMSURL` without a host name or with a query
  or a fragment, a `ConnectorType` with a quote, a backslash or a control
  character, and a `MaxCurrentA` that is infinite or below 0.1. Before, such a
  station started but could not connect or boot.

### Features

- `fleet.Plan.ProfileOf` returns the profile of one station of a fleet.

### Bug Fixes

- After a failed `StopStation` the server still knows the station, so a client
  can try again. Before, its container kept running and no call could reach
  it.
- A station that `StopFleet` stops while it starts does not keep running, and
  `StartStation` returns `Aborted`. When the station cannot be stopped, it
  keeps running, and a client can stop it.
- `StopFleet` and `RebootStation` no longer forget a station that they could
  not stop.
- A station that `StopFleet` stops while it reboots does not come back. The
  reboot then returns `Aborted`.
- `StopFleet` leaves a station alone that a client started before the fleet.
- The status message of a station in a container has its text once.
- `Station.Stop` tries again when Docker could not remove the container
  before.
- A station in a container refuses the relay with a TLS security profile, and
  the CSMS addresses `0.0.0.0` and `[::]`, before it starts.
- The removal of the container that reads the load of the machine ends after
  30 s.
- An overloaded machine stops the failed stations of a fleet first ([ADR
  0021](docs/adr/0021-stop-failed-chargers-first.md)). Before, their
  containers kept running and the guard stopped a station that worked.
- A station that waits for its turn does not start when the machine became
  busy in the meantime.
- A session whose transaction the CSMS refused fails at once, not after 60 s.
- An action by hand on a station that still starts returns `ErrNotUp`. It
  could stop the server before.
- The log of the fleet says when a reboot at the end of a session failed.
- After a failed reading, `machine` reports no old load.
- The error of an action by hand no longer names a `line 0`.
- The fleet screen forgets the marks of stations that the new fleet does not
  have. Before, an action could go to every station of the new one.
- The fleet screen shows the messages of a station again after it restarted.
  After a lost connection it stays at the message that the user reads. The
  list of events stays on the chosen event.
- `vevse messages --output json` prints valid JSON for a message that is not
  JSON.
- A comma in an address of a `csms-url` mapping of the fleet file is an error.
  Before, it was read as two values.
- `Station.Messages` delivers the last messages of a station before the
  channel closes, and none of the next start.
- The channel of `Station.Events` always closes, also when the broker is lost.
  A slow reader no longer holds up the others or a reboot: the station keeps
  its events until it reads them or the channel closes.
- `Pause`, `Resume` and `CarFault` without a car do nothing. Before, EVerest
  got a command for a car that was not there.
- A station with another OCPP version than before in the same folder starts
  without the old settings files.
- A file name with `[` or `]` in the folder no longer hides the OCPP log.
- A station with an identity above 25 characters can boot: its serial number
  is the first 25 characters of the identity.
- `carsim` refuses an infinite current.
- `mqtt.Connect` returns when its context ends. Before, a broker that did not
  answer could hold it for ever.
- The relay takes a saved address only when it is a loopback address with a
  port, and never leaves half a file.

### Documentation

- The quick start names the folder to work in, and how to see the OCPP version
  of each station.
- The README of `backend` shows where the container backend is.
- The roadmap, the testing guide and the package overview match the code
  again.

### Build System

- `rig/fleet.sh` no longer ends early when many stations failed.
- `rig/session.sh` skips the token step for the target `none`, unless
  `CONTROL_URL` is set.
- `make test-fuzz` fails when a package with fuzz tests does not compile.
- `make proto-check` also works with changes that are not committed yet.
- `image/check.sh` fails when `ldd` fails.
- CI marks the line of a compile error that `go vet` finds.
- The Session workflow also runs for changes of `internal/relay`, `chance`,
  `mqtt`, `profile`, `vevseapi` and `go.mod`.

## [v0.2.0] - 2026-12-29

A fleet mixes OCPP versions and cars, and each release has its own image.

### BREAKING CHANGES

- `fleet`: `Plan.Identities` replaces the function `Identities`, since the
  identity of a station now has its OCPP version.
- A station of OCPP 2.0.1 or 2.1 without a `meterInterval` sends no periodic
  meter values, as the profile says. Before, it sent them every 120 s.

### Features

- A fleet speaks several OCPP versions
  ([ADR 0017](docs/adr/0017-fleets-of-several-versions.md)):
  `vevse fleet run --ocpp 1.6,2.0.1,2.1`. The stations take the versions in
  sequence, or at random with `--ocpp-random`. The gRPC API has the new fields
  `StartFleetRequest.ocpp_versions` and `random_versions`,
  `FleetStation.ocpp_version` and `FleetAnswers.ocpp_version`.
- `--csms-url` sets the CSMS address of a fleet: one for all stations, or one
  per version, such as `1.6=ws://old/,2.1=ws://new/`. The gRPC API has the new
  field `StartFleetRequest.csms_urls`, and `fleet.Plan` has `CSMSURLs`.
- `--config fleet.yml` reads the options of a fleet from a YAML file
  ([ADR 0018](docs/adr/0018-config-file-of-a-fleet.md)). A flag of the command
  line wins over the file.
- A fleet can have several cars
  ([ADR 0019](docs/adr/0019-cars-of-a-fleet.md)): `--cars cars.yml` gives each
  session one of them, with a script of its own. The status and the summary
  count the sessions per car. The gRPC API has the new fields
  `StartFleetRequest.cars`, `Fleet.cars` and `FleetStation.car`, and
  `fleet.Plan` has `Cars` and `Demand`.
- `vevse --version` prints the version.
- Each release has an image with its version, such as
  `ghcr.io/evcorehq/virtual-evse:0.2.0`, and `latest` is the newest one. `vevse
  serve --backend docker` of a release starts the image of the same release.
  Before, it started `:main`, which changes.
- A guide to run a charging session in GitHub Actions and GitLab CI
  ([docs/ci.md](docs/ci.md)), and the folder [examples](examples/README.md)
  with a station, a script, a fleet and the CI files.
- `chance.Share` draws one of several choices with a chance each.
- `fleet status`, the summary and `vevse tui` show the version of each station,
  and count the sessions and the answers of the CSMS per version. The JSON of
  `fleet list` has the new member `ocpp_version`.
- `fleet run` and `fleet stop` print the last error of each station that had one.
- `profile.Profile.MeterInterval` works with OCPP 2.0.1 and 2.1 too.
- `chance.Pick` draws one of several choices from a seed.
- `rig/session.sh` runs a session of OCPP 2.0.1. `rig/fleet.sh` runs a fleet of
  all three versions, and prints what a station of each one needs.

### Bug Fixes

- A station of OCPP 2.0.1 or 2.1 that loses its power during a charge reports the
  end of the transaction at the next boot, with the reason `PowerLoss`, as one
  of OCPP 1.6 does.
- A session of a fleet fails when the CSMS refuses the start of a transaction,
  also when another transaction of the session went well.
- A `demand` before `plug-in` sets the power of the next car. Before, a fleet
  skipped it, and a single station sent it to a simulated car that was not
  there.
- A station finds its CSMS again after `network-down` or `network-loss`. Before,
  the relay could reset a new connection at a moment at which EVerest stops for
  ever, mostly with OCPP 2.0.1 and 2.1.
- `vevse tui` names the action of OCPP 2.0.1 messages and of the messages that
  only OCPP 2.1 has.

### Documentation

- The README has a quick start. It no longer names a GitHub Action and a web page,
  which do not exist.
- `tcsms` and `tcsms-load` replace `reference-csms` and `reference-csms-load`.

### Build System

- `scripts/release.sh` stops when the Full tests workflow did not pass for the
  files that it releases.
- CI and the Weekly workflow run the tests on the latest stable Go only. The
  other CI jobs still compile the module with the minimum version in `go.mod`.
- CI runs the short checks in one job. The Weekly workflow runs on Sundays and on
  `release/` branches, not on each merge to `main`. The Dependency Review
  workflow is removed; `govulncheck` still checks each pull request.
- The workflow Weekly is now Full tests, and Weekly Security is now Security.

## [v0.1.0] - 2026-12-28

The first release. The API can change in any version before v1.0.0.

### BREAKING CHANGES

- `render`: `device-model.json` has a new format: `variables`, by component
  and name, and `evses`, the number of EVSEs. The manager configuration of an
  OCPP 2.0.1 or 2.1 station names the folder `component_config`
  (`render.ComponentConfigDir`) instead of this file. A caller that starts
  EVerest without the package `backend` makes that folder with
  `render.ComponentConfig`.
- `render.Render` takes the station folder as EVerest sees it as its second
  argument, and refuses a folder that is not absolute or that holds a
  double quote, a backslash or a control character
  (`render.ErrInvalidDir`). Callers that passed only the profile add the
  folder.
  ([#13](https://github.com/evcorehq/virtual-evse/pull/13))
- `backend`: `Docker`, `RunArgs`, `Runner`, `ConfigMount` and
  `Station.Image` are gone, and so is `station.Config.Image`. That backend
  could not run the image, whose command is `vevse serve`. Use the package
  `container` instead.
- `server.NewStationFunc` returns the new interface `server.Station`.
- `server.Station` and `vevseapi.StationServiceClient` have the new methods of
  the station API (see Features), so other implementations must add them.
- `vevseapi.FleetServiceClient` and `FleetServiceServer` have the new method
  `GetMachine`, so other implementations must add it.
- `server.NewStationFunc` takes one `server.Setup`, which also names the
  folder of the station.

### Bug Fixes

- `render`, `backend`: EVerest ignored the settings of an OCPP 2.0.1 or 2.1
  station, because it reads a folder with one file for each component. The
  process backend now makes that folder from the EVerest installation and the
  profile. The image has the component files of the EVSEs, which EVerest
  does not install by default.
- `station`: `Config.EVerestDir` is checked as a slash path (`path.IsAbs`),
  since it is the folder EVerest sees on Linux. On Windows the host check
  (`filepath.IsAbs`) refused a folder such as `/etc/vevse`.

- `render`: EVerest 2026.10.0 ignored the OCPP 1.6 settings, so a 1.6
  station booted with EVerest's own identity, vendor and model. OCPPmulti
  reads the legacy 1.6 JSON only during its one-time migration into the
  device model. The manager configuration now turns that migration on,
  takes `config.json` as the base and the rendered `ocpp16.json` as the user
  config over it, and keeps every OCPP database in the station folder.
  `render.Render` now takes the station folder (see BREAKING CHANGES).
- `render`: the manager configuration starts `token_api`
  (`auth_token_provider_API`) and one `evse_api_N`
  (`evse_manager_consumer_API`) per EVSE, for the station API.
- `render`: EVerest writes the OCPP message log of a station to its own
  folder, `render.OCPPLogDir` (`ocpp-logs`) in the station folder, instead
  of the shared `/tmp/everest_ocpp_logs`, so stations no longer mix their
  logs.

- `server`: `StopAll` stops up to 16 stations at the same time, not one
  after the other.
- `vevse serve` ends an open `events` stream 5 seconds after it is told to
  stop. Before, the stream kept the server running.

### Documentation

- Each package has a README with its overview, an example and an index.
  `make readmes` writes them from the Go doc comments, and CI checks them.
- New examples for `script`, `container` and the gRPC client `vevseapi`. The
  module page lists the packages.
- ADR 0015 decides fleets of up to 100 chargers with full EVerest, one
  container each. It supersedes ADR 0010 (load testing out of scope).

### Tests

- The test fakes and the session check test pass on Windows again. The fake
  station factory joined a Windows host folder and the station id with "/" and
  used that path as the folder EVerest sees, which `render.Render` refuses. It
  now gives EVerest a Linux path. The session check test no longer writes a
  log file with a colon in its name, which Windows refuses.
  TestStart_otherCallsDoNotWait fails instead of hanging when Start ends
  before it dials.

- `rig/session.sh` runs a full OCPP 1.6 session (boot, authorize, start,
  meter values, stop) of a station in the image against a CSMS of the
  conformance rig, CitrineOS v2.1.0 or the evcore engine, and checks it in
  the station's OCPP message log (`internal/ocpplog`,
  `internal/cmd/sessioncheck`). The check reads each frame with
  `ocpp16j.Parse` and each CSMS confirmation with `ocpp16j.DecodePayload`
  into the `ocpp16messages` types, so a CSMS answer that is not valid
  OCPP 1.6 fails its step. The `Session` workflow runs it for both
  targets. New dependencies: `github.com/evcorehq/ocpp16j`,
  `ocpp16messages` and `ocpp16types` (ADR 0003).

### Build System

- The tests of `container` pass on Windows.
- Add bats tests of the release scripts (`scripts/*.bats`, from the shared
  template), the `make test-scripts` target and the CI job "Script tests",
  which the required checks now include.
- Add the virtual-evse image ([ADR 0004](docs/adr/0004-everest-image.md)):
  `image/Dockerfile` builds everest-core `2026.10.0` with the everest-ci
  build kit `v1.6.0` and no patches, with only the modules the rendered
  configuration uses, and adds Mosquitto. The `Image` workflow builds
  `linux/amd64` and `linux/arm64` on native runners and runs
  `image/check.sh`.
- The image holds the `vevse` command, built on the golang image pinned by
  digest, and runs `vevse serve` on port 50051 by default;
  `image/check.sh` checks that it answers. The `Image` workflow also runs
  when Go code changes.
- Adopt the testing policy in [docs/testing.md](docs/testing.md): each test
  file has one level (unit, functional, integration or end-to-end) set by its
  name and build constraint. CI runs every level once under `-race`, holds
  each package to 70% coverage (`cmd/*` to 50%) and checks the level of each
  test file. New `make` targets: `check`, `test-unit`, `test-functional`,
  `test-integration`, `test-coverage-html`, `lint-levels`. `make test-all`,
  `make test-postgres`, the `postgres` CI job and the `race`, `fuzz`, `bench`
  and `postgres` build tags are gone.
  ([#8](https://github.com/evcorehq/virtual-evse/pull/8))
- Add the shared tooling of the evcore Go repositories: CI (lint, tests with
  the race detector, API diff), Makefile, release script, docs layout,
  AGENTS.md and the license files.
- `scripts/annotate-go-diagnostics.sh` also works with bash 3.2, the version of
  macOS. Its tests failed there, so `scripts/release.sh` stopped before the tag.
  ([#31](https://github.com/evcorehq/virtual-evse/pull/31))
- Dependabot looks for new versions on the first day of every other month, at
  00:00 UTC, and no longer every Monday.
  ([#33](https://github.com/evcorehq/virtual-evse/pull/33))

### Features

- The weekly `Session` run charges with a fleet of 100 stations against the
  engine. [docs/load-run.md](docs/load-run.md) has the first results.
- A fleet protects the machine it runs on
  ([ADR 0016](docs/adr/0016-protect-the-machine.md)). The server refuses more
  stations than the machine can take, unless `--force` is given, and
  `--count 0`, the new default of `vevse fleet run`, `fleet start` and
  `vevse tui`, takes that safe number. While the machine is overloaded no
  station starts, and when that lasts, stations stop one by one with the new
  state `stopped`. `vevse fleet machine` and the Fleet panel of `vevse tui`
  show the load. The new package `machine` measures it.
- `vevse tui` works as lazygit: numbered panels, the keys of vim, the mouse,
  a filter for the stations (`/`), zoom (`z`), and a menu with every action
  (`?`).
- `vevse` uses more [Charm](https://charm.land) libraries: Fang styles the
  help and adds `vevse man`, and `vevse tui` has a Huh form, a progress bar
  of the sessions, a spinner while a station starts, and suggestions for any
  action (`tab`)
  ([ADR 0013](docs/adr/0013-user-surfaces.md)).
- The network of a station can be cut: `vevse network down` and `up`, the
  actions `network-down` and `network-up` of a script, and the random event
  `network-loss`, which lasts 30 s. The stations of a fleet can do it always,
  and a single one after `vevse station start --relay`
  ([ADR 0007](docs/adr/0007-ocpp-recorder.md)).
- `vevse tui` shows a fleet in the terminal, starts and stops it, changes
  its speed, does actions by hand on one, some or all stations, and follows
  the OCPP messages of a station
  ([ADR 0013](docs/adr/0013-user-surfaces.md)).
- `vevse fleet --random FILE` adds random events, each with a chance per
  charging session: `wrong-card`, `unplug-early`, `car-pause`, `car-fault`
  and `reboot`. `--seed` repeats the same events. The new package `chance`
  draws them.
- `rig/session.sh` runs a full OCPP 2.1 session with `OCPP_VERSION=2.1`, and
  the workflow Session runs it against CitrineOS v2.1.0 and the engine.
- `render.ComponentConfig` returns the device model of an OCPP 2.0.1 or 2.1
  station, and `render.ErrDeviceModel` reports a device model that does not
  fit the installed one.
- `vevse fleet` runs up to 100 stations with one profile and one script
  ([ADR 0015](docs/adr/0015-fleets.md)): `run`, `start`, `status`, `do`,
  `speed`, `stop` and `list`. It counts the completed and failed sessions,
  and the time the CSMS took to answer. The new package `fleet` and the new
  gRPC service `FleetService` hold it.
- `profile.Profile.MeterInterval` sends meter values during a transaction
  (OCPP 1.6 only). Without it a station sends none, as before.
- `vevse run FILE` runs a script on a station: `plug-in`, `unplug`,
  `token`, `demand`, `pause`, `resume`, `car-fault`, `reboot`, `wait` and
  `wait-for`, one per line. `--speed` shortens the waits, 1x to 10x. The new
  packages `script` and `pace` hold the parser, the runner and the clock.
- The station API has three new calls. `CarFault` makes the car leak
  current to earth, `RebootStation` cuts the power of a station and starts
  it again, and `WatchMessages` streams its OCPP messages. The CLI has them
  as `evse car-fault`, `station reboot` and `messages`, and `station` as
  `CarFault`, `Reboot` and `Messages`.
- `vevse serve --backend docker` runs each station in a container of its
  own, so one server runs many stations at once
  ([ADR 0015](docs/adr/0015-fleets.md)). `--image` names the image. The new
  package `container` holds the station; the server removes its containers
  when it stops, and those of a crashed server when it starts.
- CI publishes the image from `main` as
  `ghcr.io/evcorehq/virtual-evse:main` and `:sha-<commit>`, for
  `linux/amd64` and `linux/arm64`.
- `WatchEvents` sends its response header once the caller is registered, so
  a client knows from when on it misses no event.
- The station API over gRPC (roadmap phase 3, ADR 0008):
  `proto/vevse/v1/station.proto` is the contract, `vevseapi` holds the
  generated Go code, and the package `server` implements it on top of
  `station`, with the gRPC status codes the .proto names. `make proto` and
  `make proto-check` (CI job "Protos (buf)") lint the protos, regenerate
  the code and check for breaking changes, as in evcorehq/ocppapi.
- The `vevse` command (ADR 0013): `vevse serve` runs stations with the
  process backend and serves the API; `station start|stop`,
  `evse plug-in|unplug|pause|resume|demand`, `token present`, `events`
  and `version` are clients of it. They find the server with `--server` or
  `VEVSE_SERVER`, check the API version, print text or `--output json`,
  and exit 0, 1 (refused), 2 (usage) or 3 (unreachable). `serve`
  refuses the station ids `.` and `..` (InvalidArgument), which would put
  the station folder outside `--data-dir`.
- `backend`: `ErrStationExists`, `ErrBrokerInUse` and `ErrNoStation`
  build on every platform, so clients on Windows can test for them.

- Add the package `station` (roadmap phase 3): one virtual charging station,
  driven in physical terms. `New`, `Start`, `Stop`, `PlugIn`, `Unplug`,
  `SetDemand`, `Pause`, `Resume`, `PresentToken` and `Events`. `Start`
  renders the EVerest files, starts EVerest through a runtime backend and
  waits until the API modules report ready and every EVSE reports
  `Enabled`, or `Disabled` when it was made Inoperative before a restart.
  The API talks to EVerest over MQTT only and never sends an OCPP message.
  `Config.EVerestDir` names the station folder as EVerest sees it.
- `backend.Process`: the process backend (ADR 0005). It runs one station
  at a time (`ErrStationExists`). It starts the MQTT broker on
  `127.0.0.1:1883`, unless another program serves that address or the
  broker exits (`ErrBrokerInUse`), then the EVerest manager with the
  station folder as working directory, and logs both to that folder. `Stop` sends
  SIGTERM to each process group, and SIGKILL when the context ends.
- `mqtt.Client`: an MQTT 3.1.1 client on the standard library, QoS 0 only:
  `Dial`, `Connect`, `Publish`, `Subscribe` (with the + and # wildcards),
  `Done`, `Err`, `Close`, and `mqtt.Match` for topic filters. It refuses a
  topic name that is empty, over 65535 bytes or holds a wildcard, and a
  client id over 65535 bytes, with an error that wraps `ErrProtocol`. It talks to
  the EVerest broker in the same host or container, so no outside MQTT
  module is needed.
- `mqtt` names the API types of the versioned EVerest API
  (`AuthTokenProviderAPI`, `EvseManagerConsumerAPI`,
  `GenericErrorRaiserAPI`, `OCPPConsumerAPI`). The topic uses the API name
  without the `_API` suffix of the module, so the examples of `APITopic`
  are corrected.
- Add the package `carsim` (roadmap phase 3, ADR 0006): `PlugIn`,
  `SetDemand`, `Pause` and `Unplug` build the EvManager command lists, and
  `Demand` holds the current and phase count the car draws.
- Add the Go module `github.com/evcorehq/virtual-evse` (roadmap phase 2)
  with the packages `profile` (station profile and validation), `render`
  (EVerest manager YAML, OCPP 1.6 JSON, OCPP 2.0.1 and 2.1 device model
  variables), `backend` (runtime interface) and `mqtt`
  (EVerest topic names).
