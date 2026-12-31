---
title: Troubleshooting
description: What to do when a station does not connect, charge or stop.
sidebar_position: 8
---

Look at these three first:

```bash
vevse messages --station cp001            # what the station and the CSMS say
vevse events --station cp001              # what happens at the EVSE
tail -f "$HOME/vevse/cp001/everest.log"   # what EVerest says
```

A station of a fleet has its folder in `fleet-<time>`.

## `vevse messages` shows nothing

The station has not reached your CSMS. Look for `websocket` in `everest.log`.

| Reason | What to do |
| --- | --- |
| The CSMS runs on this machine, and listens on `127.0.0.1` only (Linux) | Let it listen on `0.0.0.0`, or on the Docker bridge |
| The path is missing | Many CSMSs want one, such as `/ocpp/`. The station adds its identity after it |
| The CSMS does not know the station | Create it there. `vevse fleet list` prints the identities of a fleet |
| The password is wrong | Set `basicAuthPassword` and `securityProfile`, and restart the station. With version 0.4.0 and earlier, delete its folder too |
| The address in the profile changed | See the next section |

## A station of OCPP 1.6 connects, and sends no `BootNotification`

Look for `Received a message in disconnected state` in `everest.log`. EVerest
2026.10.0 hangs when your CSMS sends a request in the first millisecond of the
connection. Boot the station again:

```bash
vevse station reboot --station cp001
```

A fleet waits two minutes for the `BootNotification`, and then the station has
failed. A reboot does not start its enrolment or its sessions again. Stop the
fleet, and start it again.

If it happens often, let your CSMS wait for the `BootNotification` before it
sends a request. Codetics OCPP 1.0.0 does not wait. Stations of 2.0.1 and 2.1 do
not hang.

## I changed the address, and nothing happens {#i-changed-the-address-and-nothing-happens}

Restart the station: it reads the profile at its start.

```bash
vevse station stop --station cp001
vevse station start --profile examples/station.json
```

Version 0.4.0 and earlier take `csmsUrl` at the first start only.
[Update the server](#update-the-server), or delete the folder of the station, such
as `$HOME/vevse/cp001`, between these two commands. Without the folder, its
transactions and its logs are gone.

## I updated vevse, and nothing changed {#update-the-server}

A server that still runs is the old version. End `vevse serve`, which stops its
stations too. Start it again with the same `--data-dir`, and then start the
stations again. If you set `--image`, name an image of the new version. Docker
looks for no newer image under a tag that it has, such as `main`. Run
`docker pull` for such an image first.

After an update from version 0.4.0 or earlier, a station forgets once what the
CSMS configured. See [the station profile](./reference/station-profile.md).

## `network down` cuts nothing, or a station stays offline

This happens with version 0.4.0 and earlier, when a station starts once with
`--relay` and once without it. Do one of these:

- [Update the server](#update-the-server), and start the station with `--relay`.
- Stop the station, delete its folder, and start it with `--relay`.

## `serve` refuses `localhost`

Each station runs in a container, where `localhost` is the container itself.
Write `ws://host.docker.internal:9000/` for a CSMS on this machine.

## The car is there, and does not charge

| `vevse events` shows | Meaning |
| --- | --- |
| `AuthRequired`, and nothing after it | No card was shown, or the CSMS refused it. The answer to `Authorize` says why |
| `Authorized`, and no `ChargingStarted` | The CSMS sent a charging profile with a limit of 0, or the car paused |
| No event at all | The command shows new events only, so start it before you plug the car in. If there is still none, the CSMS may have set the EVSE to `Inoperative` |

## The session starts without `Authorize`

The card was shown before the station was connected. A station that is offline
can accept a card by itself. Wait for the answer to `BootNotification` first.

## The meter values are missing

A single station sends none until the profile has a `meterInterval`, such as
`"10s"`. With a high `--speed` the charge can also be shorter than the interval.

## The fleet has fewer stations than I asked for

The machine was too busy, and the server protected it. The summary says which
stations never started or were stopped. Take a smaller `--count` or a longer
`--ramp`.

## A station of a fleet failed

`vevse fleet status` shows the reason in the row of the station. The most
frequent one is a card that the CSMS does not know. `vevse fleet list` prints
all cards.

## Report a problem

Open an [issue](https://github.com/evcorehq/virtual-evse/issues) with the output
of `vevse --version`, the profile without its password, and `everest.log`.
