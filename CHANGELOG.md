# Changelog

All notable changes to this project are listed in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
with the section names of Conventional Changelog. The project follows
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Build System

- Add bats tests of the release scripts (`scripts/*.bats`, from the shared
  template), the `make test-scripts` target and the CI job "Script tests",
  which the required checks now include.
- Add the virtual-evse image ([ADR 0004](docs/adr/0004-everest-image.md)):
  `image/Dockerfile` builds everest-core `2026.10.0` with the everest-ci
  build kit `v1.6.0` and no patches, with only the modules the rendered
  configuration uses, and adds Mosquitto. The `Image` workflow builds
  `linux/amd64` and `linux/arm64` on native runners and runs
  `image/check.sh`.
- Adopt the testing policy in [docs/testing.md](docs/testing.md): each test
  file has one level (unit, functional, integration or end-to-end) set by its
  name and build constraint. CI runs every level once under `-race`, holds
  each package to 70% coverage (`cmd/*` to 50%) and checks the level of each
  test file. New `make` targets: `check`, `test-unit`, `test-functional`,
  `test-integration`, `test-coverage-html`, `lint-levels`. `make test-all`,
  `make test-postgres`, the `postgres` CI job and the `race`, `fuzz`, `bench`
  and `postgres` build tags are gone.
  ([#8](https://github.com/evcorehq/virtual-evse/pull/8))
- Add the shared tooling of the evcore Go repositories: CI (lint, tests with
  the race detector, API diff), Makefile, release script, docs layout,
  AGENTS.md and the license files.

### Features

- Add the Go module `github.com/evcorehq/virtual-evse` (roadmap phase 2)
  with the packages `profile` (station profile and validation), `render`
  (EVerest manager YAML, OCPP 1.6 JSON, OCPP 2.0.1 and 2.1 device model
  variables), `backend` (runtime interface, docker backend) and `mqtt`
  (EVerest topic names).
