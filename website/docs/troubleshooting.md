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
| The password is wrong | Set `basicAuthPassword` and `securityProfile`, and restart with an empty folder |
| The station ran before with another address | See the next section |

## I changed the address, and nothing happens {#i-changed-the-address-and-nothing-happens}

A station takes `csmsUrl` at its first start only, and keeps it in its folder. A
later change of the profile does nothing. Stop the station and delete the
folder:

```bash
vevse station stop --station cp001
rm -r "$HOME/vevse/cp001"
```

A new `stationId` works too. A fleet always has new folders.

## `network down` cuts nothing, or a station stays offline

The reason is the same. With `--relay` the address in the folder is the one of
the relay, and without it the one of your CSMS. So start a station always with
`--relay`, or always without. To change, delete its folder.

## `serve` refuses `localhost`

Each station runs in a container, where `localhost` is the container itself.
Write `ws://host.docker.internal:9000/` for a CSMS on this machine.

## The car is there, and does not charge

| `vevse events` shows | Meaning |
| --- | --- |
| `AuthRequired`, and nothing after it | No card was shown, or the CSMS refused it. The answer to `Authorize` says why |
| `Authorized`, and no `ChargingStarted` | The CSMS sent a charging profile with a limit of 0, or the car paused |
| No event at all | The EVSE is not available. The CSMS may have set it to `Inoperative` |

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
