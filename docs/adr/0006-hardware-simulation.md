# ADR 0006: Hardware simulation

- **Status:** Accepted
- **Date:** 2026-12-02

## Context

EVerest needs hardware: a power board, a power meter, a car. There are two
ways to simulate it:

1. **Upstream simulators.** `YetiSimulator` (power board and meter),
   `EvManager` (car) and `SlacSimulator`. They are maintained upstream. The
   car is driven by a command list on the MQTT topic
   `everest_external/nodered/{connector_id}/carsim/cmd/execute_charging_session`.
   This topic is not part of the versioned EVerest API.
2. **Our own hardware layer.** The versioned EVerest API has
   `evse_board_support_API`, `ev_board_support_API` and `powermeter_API`. A Go
   process can play the hardware over these topics, with full control over
   control pilot states, meter values and faults.

## Decision

Start with option 1. Wrap the car commands in one Go package, so the rest of
the code never sees command strings. Use the versioned API for everything
around the hardware:

- tokens through `auth_token_provider_API`,
- faults through `generic_error_raiser_API` (replaced by
  [ADR 0025](0025-faults-and-bad-networks.md)),
- EVSE state through `evse_manager_consumer_API`.

Move to option 2 only when a scenario needs control that the upstream
simulators do not give (roadmap phase 9).

## Consequences

- The first version reuses a car and board model that EVerest maintains.
- A change to the car command syntax upstream touches one package.
- Option 2 stays open, and the station API does not change when we switch.
