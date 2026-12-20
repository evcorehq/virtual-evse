# AGENTS.md

This file is for people and coding agents who change `virtual-evse`. It lists
the tools you need, the commands to run and the rules of the project.
[CONTRIBUTING.md](CONTRIBUTING.md) explains the pull request process.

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

## Packages

| Package | Job |
| --- | --- |
| `profile` | The station profile and its validation |
| `render` | The EVerest files for a profile: manager YAML, and the 1.6 JSON or the 2.x device model variables |
| `backend` | Start and stop a station; the runtime interface and the docker backend |
| `mqtt` | The EVerest MQTT topic names |

The station API (`station`), the car commands (`carsim`), `vevse serve` and
the CLI come in roadmap phase 3.

## Prerequisites

- Go 1.26 or later (the minimum in `go.mod`).
- `make` and `git`.
- For `make lint`: [golangci-lint](https://golangci-lint.run/) v2.15.0, the
  version CI pins. It runs staticcheck, so staticcheck needs no install of
  its own.
- For `make lint-md`: [Node.js](https://nodejs.org/), for `npx`. The target
  runs markdownlint-cli at the version that CI pins.
- For `make format`: [gci](https://github.com/daixiang0/gci),
  [gofumpt](https://github.com/mvdan/gofumpt),
  [golines](https://github.com/segmentio/golines) and
  [ripgrep](https://github.com/BurntSushi/ripgrep) (`rg`).

`make api-diff` and `make release-check` download their tools with `go run`.

## Commands

The `Makefile` is the same in every Go repository of evcore. The phase 1
spike has its own scripts: see [spike/README.md](spike/README.md).

| Command | What it does |
| --- | --- |
| `make build` | Compile every package, and every command under `./cmd` into `bin/` |
| `make test` | Unit tests with the race detector and coverage (target: 100%) |
| `make test-example` | The `Example` functions |
| `make test-fuzz` | Fuzzers in `./tests_fuzz` (build tag `fuzz`), if any |
| `make test-bench` | Benchmarks in `./tests_benchmark` (build tag `bench`), if any |
| `make test-all` | Lint and every test suite, as before a release |
| `make lint` | golangci-lint and go vet with every build tag; go vet also with `GOARCH=386`. It fails on any finding |
| `make lint-md` | markdownlint on every Markdown file. It fails on any finding |
| `make format` | Format the code |
| `make api-diff` | Exported API changes compared with `origin/main` |
| `make release-check` | Exported API changes since the latest release, and the suggested next version |

## Rules

- **Spec first, EVerest second.** The OCPP specification decides what is
  correct. The spec source is the repository `aasanchez/ocpp.md`. When the
  spec is silent, EVerest is the reference, and the decision cites it.
- **Do not patch EVerest.** Use upstream releases as they are. Talk to EVerest
  only through its configuration files and MQTT. Prefer the versioned EVerest
  API (`everest_api/1/...`) over other topics
  ([ADR 0002](docs/adr/0002-upstream-everest-unchanged.md)).
- **Keep upstream knowledge in one place.** EVerest topic names, including
  the last segment of a car command topic, live in `mqtt`; what each car
  command sends and in which order lives in the `carsim` package; config
  templates live in `render`. When you rely on a new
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

- **Standard library first.** A module from outside the standard library
  comes in with the phase that needs it, in `depguard` (`golangci.yml`) and
  in the README "Dependencies" table, with its reason.
- **Licence headers.** Every source file starts with
  `SPDX-License-Identifier: MIT`. A file derived from EVerest keeps
  `Apache-2.0` and names its source.

## Markdown

`.markdownlint.json` is the same as in the sibling repositories (line length
80, tables excluded).
