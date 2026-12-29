# ADR 0021: The guard also stops failed chargers

- **Status:** Accepted
- **Date:** 2026-12-29

Adds to [ADR 0016](0016-protect-the-machine.md).

## Context

ADR 0016 says that the guard stops a charger that is done, or else the newest
one. A charger can also fail, for example when the CSMS refuses its
BootNotification. Its container stays up then, and needs as much memory as
before. The guard did not know it, so it stopped a charger that worked, or
found nothing to stop.

## Decision

The guard stops chargers in this order, one at a time:

1. a charger that has failed but still runs
2. a charger that is done
3. the newest charger that works, but never the last one

A failed charger keeps the state `failed` and the reason of its failure. The
log of the fleet says that the guard stopped it.

## Alternatives

- **Stop a charger as soon as it fails.** Its container is what shows why it
  failed, so it stays while there is room.

## Consequences

- An overloaded machine loses the container of a failed charger. Its folder,
  with the logs, stays.
