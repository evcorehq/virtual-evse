# ADR 0019: Each session of a fleet can have another car

- **Status:** Accepted
- **Date:** 2026-12-29

## Context

Every station of a fleet ran the same script in every session. So all cars drew
the same power for the same time, and all network cuts came at the same step.
A real site has other cars at each bay: a commuter that stays all day, a short
stop at full power, a hybrid on one phase. A CSMS shows other bugs with them.

## Decision

1. **A plan has cars in place of a script.** A car has a name, a share and a
   script. `--cars FILE` reads them from a YAML file, and the config file of
   [ADR 0018](0018-config-file-of-a-fleet.md) can hold them.
2. **Each session draws one car.** The share is the chance in percent, and the
   shares add up to 100. The draw depends only on the seed, the number of the
   station and the number of the session, so `--seed` repeats a run. It does
   not change the draws of the versions and of the random events.
3. **A car starts with the demand of the fleet**, not with that of the car
   before it. A `demand` before `plug-in` sets what the car draws from the
   start.
4. **The results are counted per car**, and the error of a failed session names
   its car.
5. **A script and cars exclude each other.** On the command line, `--script`
   or `--cars` replaces both of the config file.

The random events stay on top: they happen to every car.

## Alternatives

- **A car per station.** It is simpler, but a bay would see the same car all
  day, and 3 stations would never see a fourth car.
- **Random waits and currents in a script.** It gives other numbers, but the
  same course for every car. It can come later, and works with cars too.
- **Groups of stations with a script each.** It mixes what the site is with
  who comes to it.

## Consequences

- One run covers many courses of a session.
- A session has no fixed length, so the stations do not end together.
