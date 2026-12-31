---
title: Script actions
description: Every action of a script, with its command, and every session event.
sidebar_position: 2
---

A script has one action per line. Empty lines, and lines that start with `#`, do
nothing. `vevse fleet do` and the `:` line of the terminal interface take the
same words, apart from `wait` and `wait-for`.

| Action | What happens | The same as a command |
| --- | --- | --- |
| `plug-in` | The car connects | `vevse evse plug-in` |
| `unplug` | The car leaves. This also ends a fault | `vevse evse unplug` |
| `token` | The driver shows the card of `--id`, or the card of the station in a fleet | `vevse token present` |
| `token DEADBEEF` | The driver shows this card | `vevse token present --id DEADBEEF` |
| `demand 16 3` | The car draws 16 A on 3 phases. The phases are 1 or 3 | `vevse evse demand` |
| `pause` | The car stops charging, still plugged in | `vevse evse pause` |
| `resume` | The car goes on charging | `vevse evse resume` |
| `car-fault` | The car leaks current to earth, until it leaves | `vevse evse car-fault` |
| `network-down` | The connection to your CSMS breaks | `vevse network down` |
| `network-up` | The station can reach your CSMS again | `vevse network up` |
| `reboot` | The station loses power and boots again, without a car | `vevse station reboot` |
| `wait 5m` | Waits. The speed shortens it | |
| `wait-for ChargingStarted 60s` | Waits for the event, for at most this real time | |

- Times are numbers with a unit: `30s`, `5m`, `1m30s`, `1h`.
- `network-down` and `network-up` need a station with `--relay`. The stations of
  a fleet have it.
- `pause`, `resume` and `car-fault` do nothing without a car.
- `vevse run --evse 2` runs the script at another EVSE.

## Kinds of cards

`vevse token present --type` takes the token types of EVerest. The default is
`ISO14443`, an RFID card.

`Central`, `eMAID`, `MacAddress`, `ISO14443`, `ISO15693`, `KeyCode`, `Local`,
`NoAuthorization`

OCPP 1.6 sends only the identifier, as `idTag`. It has at most 20 characters
there, and at most 36 in OCPP 2.0.1 and 2.1.

## Events

`vevse events --station cp001` prints them, and `wait-for` waits for one.
EVerest names them, not OCPP.

| Event | When |
| --- | --- |
| `Enabled`, `Disabled` | The EVSE can be used, or cannot |
| `SessionStarted` | A car is there, or a card was shown |
| `AuthRequired` | The car waits for a card |
| `Authorized`, `Deauthorized` | The card was accepted, or the session lost its authorization |
| `TransactionStarted`, `TransactionFinished` | The transaction starts or ends |
| `PrepareCharging` | The station and the car get ready |
| `ChargingStarted` | Energy flows |
| `ChargingPausedEV` | The car paused |
| `ChargingPausedEVSE` | The station paused |
| `StoppingCharging`, `ChargingFinished` | The charge ends |
| `SessionFinished` | The car left |
| `SessionResumed` | EVerest found a session from before a power cut |
| `SwitchingPhases` | The station changes between one and three phases |
| `ReservationStart`, `ReservationEnd` | A reservation starts or ends |
| `PluginTimeout` | No car came in time after the card |
