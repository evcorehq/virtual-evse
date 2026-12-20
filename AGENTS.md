# AGENTS.md

This file is for people and coding agents who change `virtual-evse`. It lists
the rules of the project. The commands section will grow with the code
(roadmap phase 2).

## What this repository is

`virtual-evse` is a virtual charging station for testing OCPP central systems.
It runs the upstream EVerest stack with simulated hardware and offers a Go
station API, served over gRPC. Octane calls that API and holds the test
cases. The licence is MIT with a CLA
([ADR 0014](docs/adr/0014-licence-mit.md)). Source files carry the header
`SPDX-License-Identifier: MIT`.

Read first:

1. [docs/design.md](docs/design.md): the parts and how they fit.
2. [docs/adr/](docs/adr/README.md): the decisions. Do not work against an
   accepted ADR. To change one, write a new ADR.
3. [docs/roadmap.md](docs/roadmap.md): the current phase and what is next.
4. [docs/upstream.md](docs/upstream.md): the EVerest facts we rely on.

## Rules

- **Spec first, EVerest second.** The OCPP specification decides what is
  correct. The spec source is the repository `aasanchez/ocpp.md`. When the
  spec is silent, EVerest is the reference, and the decision cites it.
- **Do not patch EVerest.** Use upstream releases as they are. Talk to EVerest
  only through its configuration files and MQTT. Prefer the versioned EVerest
  API (`everest_api/1/...`) over other topics
  ([ADR 0002](docs/adr/0002-upstream-everest-unchanged.md)).
- **Keep upstream knowledge in one place.** Car command strings live in the
  `carsim` package; config templates live in `render`. When you rely on a new
  EVerest fact, add a row to docs/upstream.md.
- **Physical terms in the station API.** The API describes what happens to
  the station (plug in, present a token). It never sends OCPP messages.
- **Report, do not decide.** Packages return errors. They never panic, log or
  exit.
- **Definition of done.** A change updates tests, examples, godoc, README and
  docs in the same pull request.
- **Branches** follow [Conventional Branch](https://conventionalbranch.org/):
  `feature/`, `bugfix/`, `hotfix/`, `release/` or `chore/`, then a short
  description in lower case with hyphens.
- **No AI attribution** in commits, pull requests, issues, reviews or code
  comments.
- **Plain language** (ISO 24495-1) in docs, godoc and error text.

## Markdown

`.markdownlint.json` is the same as in the sibling repositories (line length
80, tables excluded).
