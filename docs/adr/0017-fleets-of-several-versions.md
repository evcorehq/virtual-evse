# ADR 0017: Fleets that speak several OCPP versions

- **Status:** Accepted
- **Date:** 2026-12-29

The limit to security profiles 0 and 1 is lifted by
[ADR 0023](0023-certificates-of-a-station.md).

Lifts the limit to OCPP 1.6 of [ADR 0015](0015-fleets.md).

## Context

Operators run chargers of several OCPP versions on one CSMS. A CSMS, and the
evcore engine, must serve OCPP 1.6, 2.0.1 and 2.1 at the same time. EVerest
speaks all three ([ADR 0011](0011-ocpp-version-order.md)), but the first
version of fleets took only OCPP 1.6, because it counted sessions from the
OCPP 1.6 messages.

## Decision

1. **A plan has a list of versions.** The stations take them in sequence:
   with `1.6,2.0.1,2.1` the fourth station speaks 1.6 again. Without a list
   every station speaks the version of the profile.
2. **Random on request.** With `--ocpp-random` each station gets one version
   of the list at random. The draw depends only on the seed and the number of
   the station, so `vevse fleet list` knows it before the start.
3. **A version that is twice in the list gets twice the stations.** There is
   no second notation for shares.
4. **A session means the same in every version**: the CSMS accepts the start
   of the transaction and answers its end. In OCPP 2.0.1 and 2.1 these are the
   TransactionEventRequests with `eventType` Started and Ended (Part 2, use
   cases E02 and E06). A token that the CSMS refuses while the transaction
   runs fails the session (use case E05).
5. **`meterInterval` works in every version.** In OCPP 2.0.1 and 2.1 it sets
   `SampledDataCtrlr.TxUpdatedInterval` (Part 2, use case J02), so that all
   stations of a fleet send meter values at the same rate. Without an interval
   the station sends none, as the profile always said. Before, a 2.x station
   used the 120 s of EVerest.
6. **The answers of the CSMS are counted per version**, since the versions
   share actions such as BootNotification.
7. **One CSMS address, or one per version.** The stations share the address of
   the profile, and `--csms-url 1.6=URL,2.1=URL` gives versions their own.
   Some CSMSs listen on a port per version. The server checks every address
   before it starts a station.

The rest of the profile is shared. One EVSE per charger and security profiles
0 and 1 stay the limits.

## Alternatives

- **One profile file per version.** Each group could have its own settings,
  but a fleet would need several files and a rule to split the count.
- **Random only.** A small fleet can then miss a version, so a test of three
  chargers would not cover the three versions.
- **Blocks of stations, such as the first third.** The guard of
  [ADR 0016](0016-protect-the-machine.md) stops the newest stations first, so
  it would take away the last version.

## Consequences

- One run tests a CSMS with all versions at once.
- `internal/ocpplog` needs the OCPP 2.0.1 libraries of evcorehq too.
- The safe number of chargers must fit the version that needs most. A 2.x
  charger needs 83 MB and a 1.6 charger 81 MB, so the 100 MB of
  [ADR 0016](0016-protect-the-machine.md) fit all three
  ([load-run.md](../load-run.md)).
  `rig/usage.sh` measures each version ([load-run.md](../load-run.md)).
