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
| `charger` | The ready-made types of charger: the hardware of each; it does no I/O |
| `render` | The EVerest files for a profile: manager YAML, and the 1.6 JSON or the 2.x device model variables |
| `backend` | Start and stop EVerest on this host; the runtime interface and the process backend |
| `container` | One station in a container of its own, driven over `vevseapi`; the only package that runs the docker CLI |
| `mqtt` | The EVerest MQTT topic names, and the MQTT client (QoS 0, standard library only) |
| `carsim` | The car command strings of EvManager; the only package that knows them |
| `fault` | The faults of the hardware and the messages that raise them; the only package that knows them |
| `station` | The station API: start, stop, plug in, present a token, session events |
| `fleet` | Run up to 100 stations with one plan, and count their sessions from their OCPP messages |
| `machine` | Read the load of the machine that runs the stations, and say how many more it can take |
| `chance` | Read a table of random events and draw them, or one of several choices, from a seed; it makes nothing happen |
| `script` | Read and run the scripts of `vevse run`; no OCPP, no verdicts |
| `pace` | The clock of the waits of a script: speed 1 to 10 |
| `server` | The station API over gRPC (implements `vevseapi`) |
| `vevseapi` | Generated from `proto/vevse/v1/*.proto` by `make proto`; never edit by hand |
| `cmd/vevse` | The `vevse` command: `serve` and its client commands |
| `internal/testutil` | Fakes of EVerest (runtime and bus) for the server and CLI tests |
| `internal/remote` | A station of another `vevse serve`, over `vevseapi`, with the methods of `station` |
| `internal/ocppfile` | Splits EVerest's OCPP message log into messages, and follows it |
| `internal/ocpplog` | Reads a station's OCPP message log and checks the 1.6, 2.0.1 or 2.1 session in it |
| `internal/relay` | Stands between a station and its CSMS, to cut the network; it reads no OCPP |
| `internal/tui` | The terminal interface of `vevse tui`: a client of `vevseapi`, no state of its own |
| `internal/cmd/sessioncheck` | The check of [rig/session.sh](rig/README.md); not part of the public API |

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

`make api-diff`, `make release-check`, `make test-coverage` and
`make lint-levels` download their tools with `go run`.

## Commands

The `Makefile` is the same in every Go repository of evcore. The phase 1
spike has its own scripts: see [spike/README.md](spike/README.md).

| Command | What it does |
| --- | --- |
| `make build` | Compile every package, and every command under `./cmd` into `bin/` |
| `make test` | Coverage run of every level, then the fuzzers |
| `make check` | Lint, unit, functional and integration tests, and build: what CI checks |
| `make test-unit` | Unit tests only (`*_test.go`, `-tags=unit`) |
| `make test-functional` | Functional tests only (`*_functional_test.go`, `-tags=functional`) |
| `make test-integration` | Integration tests only (`*_integration_test.go`, `-tags=integration`), on PostgreSQL 16 in Docker |
| `make test-race` | Every level with the race detector |
| `make test-coverage` | Every level under `-race`, each package held to its floor (70%, `cmd/*` 50%) |
| `make test-coverage-html` | The coverage report, in `reports/coverage.html` |
| `make test-example` | The `Example` functions |
| `make test-fuzz` | Each fuzz target for `FUZZ_TIME` (default `100000x`, inputs) |
| `make test-bench` | Benchmarks, saved to `reports/bench.txt` |
| `make test-scripts` | The bats tests of the shell scripts (`scripts` and `rig`). Needs bats 1.13.0 |
| `make lint` | golangci-lint, go vet (also with `GOARCH=386`) and the test-levels check. It fails on any finding |
| `make lint-levels` | The test-levels check alone (docs/testing.md section 4) |
| `make lint-md` | markdownlint on every Markdown file. It fails on any finding |
| `make readmes` | Write the README of each package inside the module from its Go comments and examples |
| `make lint-readmes` | Check that those READMEs are up to date |
| `make format` | Format the code |
| `goreleaser release --snapshot --clean --skip=sign` | Build the packages and the archives in `dist/` |
| `make api-diff` | Exported API changes compared with `origin/main` |
| `make release-check` | Exported API changes since the latest release, and the suggested next version |

## Rules

- **Tests follow [docs/testing.md](docs/testing.md).** Each test file has
  one level, set by its name and build constraint; a change adds the tests
  its section 3 asks for.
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
- **Keep the website true.** `website/` shows recorded output. When the output of
  a command changes, record it again (docs/recordings/README.md).
- **Physical terms in the station API.** The API describes what happens to
  the station (plug in, present a token). It never sends OCPP messages.
- **Report, do not decide.** Packages return errors. They never panic, log or
  exit.
- **Definition of done.** A change updates tests, examples, godoc, README and
  docs in the same pull request.
- **Package READMEs.** `make readmes` writes the README of every package
  below the module root. Change the package comment or the example, not the
  README.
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
