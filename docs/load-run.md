# A run of 100 stations

On 2026-12-26 a fleet of 100 stations charged against our engine. All 300
charging sessions were completed, and none failed.

| Setting | Value |
| --- | --- |
| Machine | 4 CPUs, 16 GB, Linux |
| On the same machine | The stations, the engine (gateway and core), its database, `reference-csms` |
| EVerest | 2026.10.0, OCPP 1.6, one container per station |
| Engine | The commits of the conformance rig at `fbc163e` |
| Fleet | 100 stations, 3 sessions each, started within 90 s |
| Script | 11.5 minutes per session, at 10x |

## The machine

| | Before | With 100 stations |
| --- | --- | --- |
| Memory in use | 2.1 GB with 19 stations | 9.2 GB |
| CPUs in use | | 78 % |

A station takes about 87 MB of memory and 2.9 % of a CPU on average. The safe
number of stations ([ADR 0016](adr/0016-protect-the-machine.md)) comes from
these figures.

## The answers of the CSMS

The times are those that the stations saw.

| Request | Count | Average | Longest |
| --- | --- | --- | --- |
| Authorize | 300 | 287 ms | 4.6 s |
| BootNotification | 100 | 378 ms | 5.3 s |
| StartTransaction | 300 | 261 ms | 5.3 s |
| StopTransaction | 300 | 263 ms | 5.6 s |
| StatusNotification | 1,100 | 255 ms | 5.1 s |
| MeterValues | 600 | 250 ms | 4.3 s |
| Heartbeat | 390 | 257 ms | 4.5 s |

- The engine shares its CPUs with 100 stations here. The times show that the
  machine was full, not how fast the engine is. For that, run the CSMS on a
  machine of its own.
- The engine refused the 100 SecurityEventNotification requests with
  `NotImplemented` at that commit.
- In a second run, compilers worked on the same machine. All 300 sessions were
  completed again, but the longest answer took 25 s.

## Run it again

```sh
KEEP_UP=1 rig/session.sh engine ../ocpp-conformance out/engine
STATIONS=100 SESSIONS=3 RAMP=90s rig/fleet.sh out/engine/fleet
```

It takes about 6 minutes. The workflow
[session.yml](../.github/workflows/session.yml) does the same every Monday, and
shows the summary on the page of the run.
