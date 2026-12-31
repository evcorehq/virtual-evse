# Architecture decision records

Each record states one decision, why we took it and what follows from it. A
new decision gets the next number. To change a decision, add a new record and
mark the old one "Superseded by ADR NNNN".

| ADR | Decision |
| --- | --- |
| [0001](0001-licence.md) | Licence: AGPL-3.0-only (superseded by 0014) |
| [0002](0002-upstream-everest-unchanged.md) | Run upstream EVerest unchanged; contract is config files and MQTT |
| [0003](0003-go.md) | Go for the station API and tools |
| [0004](0004-everest-image.md) | One image with EVerest, the broker and `vevse`, built from a release tag (image tag superseded by 0020) |
| [0005](0005-runtime.md) | Runtime: native processes on Linux, or one container per station |
| [0006](0006-hardware-simulation.md) | Upstream hardware simulators first, own hardware layer later |
| [0007](0007-ocpp-recorder.md) | OCPP recorder as a WebSocket proxy outside EVerest (network cut superseded by 0022) |
| [0008](0008-octane-integration.md) | Test cases stay in Octane; virtual-evse is a station backend behind a gRPC API |
| [0009](0009-behaviour-tier-reporting.md) | Behaviour-tier results are reported apart from wire conformance |
| [0010](0010-load-testing-out-of-scope.md) | Load testing is out of scope (superseded by 0015) |
| [0011](0011-ocpp-version-order.md) | OCPP 1.6, 2.0.1 and 2.1 from the start |
| [0012](0012-following-upstream.md) | Follow EVerest releases with a weekly bump pull request |
| [0013](0013-user-surfaces.md) | One binary: CLI first, TUI, basic web page, gRPC; Docker image and GitHub Action (Action superseded by 0020) |
| [0014](0014-licence-mit.md) | Licence: MIT with a CLA |
| [0015](0015-fleets.md) | Fleets of up to 100 chargers with full EVerest, one container each |
| [0016](0016-protect-the-machine.md) | A fleet has a safe number of chargers, and stops chargers when the machine is overloaded |
| [0017](0017-fleets-of-several-versions.md) | A fleet can speak several OCPP versions, in sequence or at random |
| [0018](0018-config-file-of-a-fleet.md) | A YAML file can hold the options of a fleet |
| [0019](0019-cars-of-a-fleet.md) | Each session of a fleet can have another car, with a script of its own |
| [0020](0020-release-images-and-ci-jobs.md) | An image per release, and CI jobs in place of an Action |
| [0021](0021-stop-failed-chargers-first.md) | An overloaded machine stops failed chargers first |
| [0022](0022-network-cut-with-tls.md) | The network cut is an HTTP proxy that EVerest gets from its environment |
| [0023](0023-certificates-of-a-station.md) | A profile has the root of the CSMS and a client certificate; a fleet has a CA |
| [0024](0024-same-operations-in-tui-and-cli.md) | The TUI and the CLI have the same operations |
| [0025](0025-faults-and-bad-networks.md) | Faults of the hardware, bad networks, and a list of actions in the TUI |
| [0026](0026-the-csms-signs-the-certificates.md) | A fleet can let the CSMS sign its certificates, through an Octane adapter |
| [0027](0027-types-of-charger.md) | A list of ready-made types of charger, which the client puts in the profile |
| [0028](0028-dc-charging.md) | DC charging with DIN SPEC 70121 and ISO 15118-2, on a network link inside the container |
