# Changelog

All notable changes to this project are listed in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
with the section names of Conventional Changelog. The project follows
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Build System

- Add the shared tooling of the evcore Go repositories: CI (lint, tests with
  the race detector, API diff), Makefile, release script, docs layout,
  AGENTS.md and the license files.

### Features

- Add the Go module `github.com/evcorehq/virtual-evse` (roadmap phase 2)
  with the packages `profile` (station profile and validation), `render`
  (EVerest manager YAML, OCPP 1.6 JSON, OCPP 2.0.1 and 2.1 device model
  variables), `backend` (runtime interface, docker backend) and `mqtt`
  (EVerest topic names).
