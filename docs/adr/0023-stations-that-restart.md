# 0023. A station restarts by itself, and follows its profile

- Status: Accepted
- Date: 2026-12-31

## Context

After a `Reset` from the CSMS EVerest answers `Accepted` and ends. It leaves the
boot to the system that runs it ([upstream.md](../upstream.md)), and here nothing
did it: the station stayed off. OCPP expects that it restarts (1.6 section 5.14,
2.0.1 and 2.1 Part 2, use cases B11 and B12).

EVerest also reads the settings of the profile only while it has no database. So
a changed profile, such as another address of the CSMS, had no effect until
somebody deleted the folder of the station.

## Decision

1. **`station` boots EVerest again whenever it ends by itself.** `backend.Runtime`
   tells when that is. Reset and crash look the same from outside, and a real
   station has a watchdog for the second. The relay and the message streams go on,
   the car is gone, and the event streams end, as with `Reboot`.
2. **Another profile takes effect at the next start.** When the rendered settings
   differ from those of the last start, `station` removes the settings
   databases of EVerest. With the same ones it keeps them, because they hold
   what the CSMS set.
   A restart and a reboot never change the settings.

## Alternatives

- **A restart only after a `Reset`.** It would need to read the OCPP messages in
  `station`, which knows nothing about OCPP, and a crash would still leave a dead
  station that looks alive.
- **Write a changed setting into the database.** Its layout belongs to EVerest
  ([ADR 0002](0002-upstream-everest-unchanged.md)).

## Consequences

- An EVerest that crashes again and again starts again and again. `everest.log`
  has each end.
- A changed profile also resets what the CSMS set. The transactions, the logs and
  the certificates stay.
