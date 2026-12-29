# A run of 100 stations

On 2026-12-26 a fleet of 100 stations charged against our engine. All 300
charging sessions were completed, and none failed.

| Setting | Value |
| --- | --- |
| Machine | 4 CPUs, 16 GB, Linux |
| On the same machine | The stations, the engine (gateway and core), its database, `tcsms` |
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

## Every OCPP version

On 2026-12-29 the workflow [session.yml](../.github/workflows/session.yml) ran
four fleets of 100 stations, one after the other, on a GitHub runner with 4 CPUs
and 15.3 GB: one fleet per OCPP version, and one with all three. Each station
ran 3 sessions at 10x. All 1,200 charging sessions were completed.

| OCPP | Memory of a station | CPU of a station |
| --- | --- | --- |
| 1.6 | 81 MB | 2.0 % |
| 2.0.1 | 83 MB | 2.0 % |
| 2.1 | 83 MB | 2.0 % |

- The memory is that of the container. The machine as a whole gave up 86 to
  88 MB per station.
- The three versions need the same in the mixed fleet.
- So the safe number stays at 100 MB and 20 stations per CPU for every version.
- The answers took 6 to 16 ms on average, and SecurityEventNotification about
  50 ms. The fleet of 2.0.1 is the exception: its TransactionEvent took
  123 ms on average and 2.1 s at most. That fleet ran at 08:45. At each quarter
  of the hour EVerest sends the clock-aligned meter values (OCPP 2.0.1 and 2.1
  Part 2, use case J01), so 100 stations sent them in the same second. In an
  earlier run it was the same at 08:15.

## Run it again

```sh
KEEP_UP=1 rig/session.sh engine ../ocpp-conformance out/engine
STATIONS=100 SESSIONS=3 RAMP=90s rig/fleet.sh out/engine/fleet
```

It takes about 6 minutes. To measure one version, add `OCPP=2.1`. The workflow
[session.yml](../.github/workflows/session.yml) does the same every Monday, and
shows the summary on the page of the run.
