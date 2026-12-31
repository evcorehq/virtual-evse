---
title: OCPP messages
description: The messages that a station sends, and the commands of a CSMS that we tried.
sidebar_position: 5
---

EVerest decides what a station sends. This page shows what we saw in recorded
runs against the evcore engine, with EVerest 2026.10.0.

## What causes a message

| What happens | OCPP 1.6 | OCPP 2.0.1 and 2.1 |
| --- | --- | --- |
| The station boots | `BootNotification`, `StatusNotification`, `SecurityEventNotification` | The same |
| The car connects | `StatusNotification` with `Preparing` | `StatusNotification` with `Occupied` |
| The driver shows a card | `Authorize` | `Authorize` |
| The transaction starts | `StartTransaction` | `TransactionEvent` with `Started` |
| Energy flows | `StatusNotification` with `Charging`, then `MeterValues` | `TransactionEvent` with `Updated` |
| The car leaves | `StopTransaction` | `TransactionEvent` with `Ended` |
| Nothing for a while | `Heartbeat` | `Heartbeat` |
| The car leaks current | `StatusNotification` with `OtherError` | `NotifyEvent` in OCPP 2.1 |
| The power comes back in a transaction | `StopTransaction` with `PowerLoss` | `TransactionEvent` with `Ended` and `PowerLoss` |

The [message explorer](../how-it-works.mdx#one-action-many-messages) shows the
full messages. `vevse messages --station cp001` prints yours.

- In OCPP 1.6 `SecurityEventNotification` belongs to the security extension. A
  CSMS without it answers `NotImplemented`, and the station goes on.
- In OCPP 1.6 a station can send a `DataTransfer` that asks for an ISO 15118
  certificate (`SignCertificate`). A CSMS without Plug and Charge can refuse it.
- At each quarter of the hour, stations with OCPP 2.0.1 and 2.1 also send
  clock-aligned meter values. In a large fleet they all come in the same second.

## Commands of your CSMS

We sent these to one station of each version. It accepted them all:

| Command | OCPP 1.6 | OCPP 2.0.1 and 2.1 | What we saw |
| --- | --- | --- | --- |
| Start remotely | `RemoteStartTransaction` | `RequestStartTransaction` | A plugged-in car started a transaction |
| Stop remotely | `RemoteStopTransaction` | `RequestStopTransaction` | The transaction ended with the reason `Remote` |
| Limit the power | `SetChargingProfile` | `SetChargingProfile` | `Accepted` |
| Change the availability | `ChangeAvailability` | `ChangeAvailability` | `Accepted`, out of service and back |
| Read a setting | `GetConfiguration` | `GetVariables` | The value |
| Change a setting | `ChangeConfiguration` | `SetVariables` | `Accepted` |
| Ask for a message | `TriggerMessage` | `TriggerMessage` | `Accepted` |
| Unlock the connector | `UnlockConnector` | `UnlockConnector` | `Unlocked` |
| Clear the cache | `ClearCache` | `ClearCache` | `Accepted` |
| Read the list version | `GetLocalListVersion` | `GetLocalListVersion` | Version 0: the list is empty |
| Restart | `Reset` | `Reset` | `Accepted`, and the station boots again. See below |

libocpp knows more than these. We have not tried the others.

### After a `Reset`

The station boots again by itself, a few seconds later. No car is plugged in then.

| Reset | What the station sends |
| --- | --- |
| OCPP 1.6, during a transaction | `StopTransaction` with `SoftReset`, then `BootNotification` |
| `Immediate` during a transaction | `TransactionEvent` `Ended` with `ImmediateReset`, then `BootNotification` with `RemoteReset` |
| `OnIdle` during a transaction | `Scheduled`. After the transaction, `BootNotification` with `ScheduledReset` |
| Of one EVSE, with `evseId` | `Rejected`, because EVerest cannot do it |

After a `Reset`, version 0.4.0 and earlier stay off until `vevse station reboot`.

## Not in EVerest

The periodic event streams of OCPP 2.1 (use cases N11 to N14) do not exist in
EVerest 2026.10.0. They are the only ones that use the message type `SEND`.
