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
| `maxCurrentA` | Yes | The most current per phase of each EVSE, at least 0.1 A |
| `vendor`, `model` | Yes | For BootNotification, 1 to 20 bytes each |
| `firmwareVersion` | Yes | For BootNotification, 1 to 50 bytes |
| `meterInterval` | | The time between two meter values, such as `"10s"`, in whole seconds. Without it a single station sends none, and a station of a fleet sends one every 60 s |

With OCPP 1.6 the vendor, the model and the firmware version have printable
ASCII characters only.

## Where this is not OCPP

- The upper limit of 100 EVSEs is one of virtual-evse. OCPP has none.
- In OCPP the firmware version is optional. EVerest needs one.
- OCPP 2.0.1 and 2.1 allow a vendor name of 50 characters. EVerest takes 20.

## Change the profile

A station keeps its OCPP settings in its folder, `<data-dir>/<station>`, also what
your CSMS changes there. To use another profile, stop the station and start it with
the new one. When a setting in the profile is another one than at the last start,
the station takes all of them from the profile again, and forgets what your CSMS
changed. With the same profile it keeps that.
