# ADR 0014: Licence: MIT with a CLA

- **Status:** Accepted
- **Date:** 2026-12-20
- **Supersedes:** [ADR 0001](0001-licence.md)

## Context

ADR 0001 chose `AGPL-3.0-only`. Since then, every evcore repository is moving
to one licence: MIT, with a Contributor License Agreement, copyright holder
Alexis Sánchez. Octane is still Apache-2.0 on the day this ADR is written. Every piece must be usable alone, by anyone, in any project.
The AGPL works against that: it kept Octane from importing virtual-evse
packages and forced a second licence on the `.proto` file.

Every commit in this repository is by Alexis Sánchez, the only copyright
holder, so the licence can change without outside consent.

## Decision

- Use the MIT License (SPDX: `MIT`), copyright Alexis Sánchez.
- Every contributor accepts the [CLA](../../CLA.md) by opening a pull
  request.
- Source files carry the header `SPDX-License-Identifier: MIT`, in the
  comment style of the file.

## Consequences

- Octane and any other project may import virtual-evse Go packages,
  including a generated gRPC client. [ADR 0008](0008-octane-integration.md)
  is updated.
- The `.proto` file of the station API has the same licence as the rest of
  the repository. It needs no second licence.
- EVerest (Apache-2.0) still runs as a separate program in its own
  container and is not linked ([ADR 0002](0002-upstream-everest-unchanged.md)).
  Apache-2.0 code copied into this repository keeps its own licence notice.
- Code that Octane or another project copies or imports from virtual-evse
  must keep the MIT copyright and permission notice. It is the only
  condition MIT sets, and it matters while Octane is Apache-2.0.
- The CLA lets the copyright holder relicense later without asking every
  contributor.
