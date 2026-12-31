---
title: The station profile
description: Every field of the JSON file that describes a station.
sidebar_position: 3
---

The profile describes one station. `vevse station start --profile` reads it as
JSON, and a [fleet file](./fleet-file.mdx) holds it as YAML.

```json title="examples/station.json"
{
  "ocppVersion": "1.6",
  "stationId": "cp001",
  "csmsUrl": "ws://host.docker.internal:9000/",
  "evses": 1,
  "connectorType": "cType2",
  "maxCurrentA": 32,
  "vendor": "evcore",
  "model": "virtual-evse",
  "firmwareVersion": "0.1"
}
```

| Field | Needed | Value |
| --- | --- | --- |
| `ocppVersion` | Yes | `1.6`, `2.0.1` or `2.1`. A fleet can set it with `--ocpp` |
| `stationId` | Yes | The identity: 1 to 48 of `a-z`, `A-Z`, `0-9` and `*-_=+\|@.` |
| `csmsUrl` | Yes | The address of your CSMS, without the identity. `ws://` for security profiles 0 and 1, `wss://` for 2 and 3 |
| `securityProfile` | | 0 (the default) to 3. See [security profiles](../guides/connect-your-csms.mdx#security-profiles) |
| `basicAuthPassword` | With profiles 1 and 2 | 16 to 40 characters |
| `evses` | Yes | 1 to 100, with one connector each. A fleet needs 1 |
| `connectorType` | Yes | An EVerest connector type, such as `cType2` |
| `maxCurrentA` | Yes | The most current of each EVSE, at least 0.1 A: per phase, or of the cable of a DC charger |
| `phases` | | The phases of each EVSE: 1 or 3, the default. A DC charger needs 3 |
| `dcPowerW` | | The most power of each EVSE, in watt. It makes a DC charger |
| `dcVoltageV` | With `dcPowerW` | The highest voltage of a DC charger, 400 to 1000 V |
| `vendor`, `model` | Yes | For BootNotification, 1 to 20 bytes each |
| `firmwareVersion` | Yes | For BootNotification, 1 to 50 bytes |
| `meterInterval` | | The time between two meter values, such as `"10s"`, in whole seconds. Without it a single station sends none, and a station of a fleet sends one every 60 s |
| `csmsRootCa` | | The root certificates that the station trusts for the CSMS, as PEM text. `--csms-root-ca` takes a file |
| `certificate`, `certificateKey` | With profile 3 | The client certificate, with its intermediates, and its key, as PEM text. `--certificate` and `--certificate-key` take files. A fleet takes a CA in their place |
| `organizationName`, `countryName` | For certificates that the CSMS signs | The operator that owns the station, 1 to 64 printable ASCII characters, and its country as two capital letters, such as `ES`. Set both, or neither |

With OCPP 1.6 the vendor, the model and the firmware version have printable ASCII
characters only.

[`--charger`](../guides/charger-types.mdx) sets `evses`, `connectorType`,
`maxCurrentA`, `phases`, `dcPowerW`, `dcVoltageV` and `model` for you, and wins
over the file.

## Where this is not OCPP

- With one phase, a station of OCPP 2.0.1 or 2.1 reports `SupplyPhases` 1 for the
  charging station, but EVerest reports 3 for its EVSEs, and three times their
  power.
- A DC charger reports `SupplyPhases` 3 with OCPP 2.0.1 and 2.1. The
  specification says 0 for DC. `EVSE.Power` has a `maxLimit` 11% above the power
  of the charger.
- With AC, a `maxCurrentA` above 80 A gives a car 80 A, the most that an AC
  charger can offer.
- The upper limit of 100 EVSEs is one of virtual-evse. OCPP has none.
- In OCPP the firmware version is optional. EVerest needs one.
- In OCPP a certificate request needs the organization name only. EVerest needs the
  country too.
- OCPP 2.0.1 and 2.1 allow a vendor name of 50 characters. EVerest takes 20.
- OCPP 2.0.1 and 2.1 allow an organization name with accents. EVerest writes them
  wrong in the certificate request, so virtual-evse refuses them.

## When you change the profile

A changed profile applies at the next start of the station. The station keeps its
state in its folder, `<data-dir>/<station>`. When you change an OCPP setting,
such as the address or the password, or its current or phases, it forgets what
the CSMS configured. It keeps its transactions. `--relay` changes no OCPP
setting.

To start with nothing, delete the folder.

Version 0.4.0 and earlier take the OCPP settings, such as `csmsUrl` and
`basicAuthPassword`, at the first start only. A station of OCPP 1.6 that one of
them started again with a changed profile still has the old settings. After the
upgrade, the first start applies the current ones, so keep the folder. For every
station, also with the same profile, that first start forgets the configuration
that the CSMS set. Let the CSMS set it again. The transactions, the charging
profiles and the local authorization list stay.

All of this is about a single station, which keeps its folder. Each start of a
fleet makes new stations in a new folder, `fleet-<time>`.
