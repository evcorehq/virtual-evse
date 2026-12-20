# ADR 0001: Licence

- **Status:** Superseded by [ADR 0014](0014-licence-mit.md)
- **Date:** 2026-12-02

## Context

virtual-evse runs EVerest and works next to Octane. EVerest and Octane use
the Apache License 2.0. The project owner chose a copyleft licence that also
covers use over a network.

## Decision

Use the GNU Affero General Public License, version 3 only
(SPDX: `AGPL-3.0-only`).

## Consequences

- Anyone who changes virtual-evse and offers it to others, also as a network
  service, must publish their changes under the same licence.
- EVerest runs as a separate program in its own container. virtual-evse does
  not link it, so the EVerest licence (Apache-2.0) and ours do not mix.
- Apache-2.0 code (for example from Octane or from EVerest templates) may be
  copied into virtual-evse. The other way is not allowed: AGPL code cannot go
  into an Apache-2.0 project.
- Octane (Apache-2.0) must not import virtual-evse Go packages, because the
  combined Octane binary would then fall under the AGPL. Octane talks to
  virtual-evse over a network API instead, with its own Apache-2.0 client
  ([ADR 0008](0008-octane-integration.md)).
- Source files carry the header
  `// SPDX-License-Identifier: AGPL-3.0-only`.
