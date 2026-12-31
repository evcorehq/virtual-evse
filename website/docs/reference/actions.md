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
| `fault lock-stuck` | The station gets a [fault](#faults) | `vevse fault raise lock-stuck` |
| `clear-fault lock-stuck` | This fault ends. Without a name, every fault ends | `vevse fault clear lock-stuck` |
| `network-degrade delay=2s` | The connection gets bad. See [below](#a-bad-network) | `vevse network degrade --delay 2s` |
| `network-down` | The connection to your CSMS breaks | `vevse network down` |
| `network-up` | The station can reach your CSMS again | `vevse network up` |
| `reboot` | The station loses power and boots again, without a car | `vevse station reboot` |
| `wait 5m` | Waits. The speed shortens it | |
| `wait-for ChargingStarted 60s` | Waits for the event, for at most this real time | |

- Times are numbers with a unit: `30s`, `5m`, `1m30s`, `1h`.
- The network actions need a station with `--relay`. The stations of a fleet have
  it.
- `pause`, `resume` and `car-fault` do nothing without a car.
- `vevse run --evse 2` runs the script at another EVSE.

## A bad network

`network-degrade` takes one or more of these. It replaces what the network was
before, until `network-up` or `network-down`.

| Word | What happens |
| --- | --- |
| `delay=2s` | Each piece of data needs 2 seconds, in each direction |
| `rate=500` | At most 500 bytes per second, in each direction |
| `break-every=30s` | The connection breaks again and again, on average after 30 seconds |
| `silent` | The connection stays open, but nothing gets through |

## Faults

`vevse fault kinds` prints this list.

| Fault | What happens | `errorCode` in OCPP 1.6 | `vendorErrorCode` in 1.6 | `techCode` in 2.0.1 and 2.1 |
| --- | --- | --- | --- | --- |
| `emergency-stop` | Somebody presses the emergency stop | `OtherError` | `CX008` | `CX008` |
| `lock-stuck` | The cable stays locked | `ConnectorLockFailure` | `CX001` | `CX001` |
| `lock-forced` | Somebody pulls the cable out of its lock | `OtherError` | `ConnectorLockUnexpectedOpen` | `connector_lock/ConnectorLockUnexpectedOpen` |
| `broken-latch` | The latch of the connector is broken | `OtherError` | `CX025` | `CX025` |
| `cut-cable` | Somebody cuts the cable | `OtherError` | `CX026` | `CX026` |
| `partial-insertion` | The connector is not all the way in | `OtherError` | `CX020` | `CX020` |
| `tilt` | The station leans, as after a crash | `OtherError` | `TiltDetected` | `evse_board_support/TiltDetected` |
| `water` | Water is in the station | `OtherError` | `WaterIngressDetected` | `evse_board_support/WaterIngressDetected` |
| `enclosure-open` | The enclosure is open | `OtherError` | `EnclosureOpen` | `evse_board_support/EnclosureOpen` |
| `ground-failure` | Current leaks to earth in the station | `GroundFailure` | `CX002` | `CX002` |
| `over-current` | The current is too high | `OverCurrentFailure` | `CX004` | `CX004` |
| `over-voltage` | The voltage is too high | `OverVoltage` | `CX005` | `CX005` |
| `under-voltage` | The voltage is too low | `UnderVoltage` | `CX006` | `CX006` |
| `connector-voltage` | The connector has a voltage when it should not | `OtherError` | `CX024` | `CX024` |
| `power-loss` | The grid is gone | `OtherError` | `CX015` | `CX015` |
| `brown-out` | The supply of the board is too low | `OtherError` | `BrownOut` | `evse_board_support/BrownOut` |
| `high-temperature` | The station is hot, and goes on | `HighTemperature` | `CX003` | `CX003` |
| `cable-warm` | The cable is warm, and the station goes on | `OtherError` | `CX018` | `CX018` |
| `cable-hot` | The cable is too hot to go on | `OtherError` | `CX019` | `CX019` |
| `contactor` | The contactor does not switch | `OtherError` | `CX017` | `CX017` |
| `pilot` | The control pilot is wrong | `OtherError` | `CX014` | `CX014` |
| `proximity` | The proximity pilot is wrong | `OtherError` | `CX023` | `CX023` |
| `vehicle-mode` | The car is in a mode that cannot charge | `OtherError` | `CX010` | `CX010` |
| `power-meter` | The power meter does not answer | `PowerMeterFailure` | none | `powermeter/CommunicationFault` |
| `energy-management` | The energy management fails | `OtherError` | `EnergyManagement` | `evse_board_support/EnergyManagement` |
| `permanent` | The board has failed for good | `OtherError` | `PermanentFault` | `evse_board_support/PermanentFault` |

The codes come from real runs. In OCPP 1.6 the station sends the code in a first
`StatusNotification`, and then a second one with `Faulted` and `OtherError`. In
2.0.1 and 2.1 it sends `NotifyEvent`, and `StatusNotification` with `Faulted`.

The station stops the charge until the fault ends. Only `high-temperature` and
`cable-warm` let it go on: the station reports the error, and not `Faulted`.

EVerest chooses these codes. For `contactor`, OCPP 1.6 has the more exact
`PowerSwitchFailure`, but EVerest sends `OtherError`.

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
