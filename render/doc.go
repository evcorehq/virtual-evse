// SPDX-License-Identifier: MIT

// Package render turns a station profile into the files EVerest reads.
//
// [Render] returns the manager configuration, a YAML file that lists the
// EVerest modules of one station and connects them, and the OCPP settings:
//
//   - OCPP 1.6: the libocpp 1.6 JSON configuration, which the OCPPmulti
//     module reads from ChargePointConfigPath.
//   - OCPP 2.0.1 and 2.1: the device model variables that differ from the
//     EVerest defaults, such as the CSMS URL in NetworkConnectionProfiles
//     and the version in InternalCtrlr.SupportedOcppVersions.
//
// The manager template derives from the SIL configuration
// config-sil-ocpp-multi.yaml of EVerest everest-core 2026.10.0, so the
// rendered file keeps that file's Apache-2.0 header. Every upstream fact the
// templates rely on is listed in docs/upstream.md.
//
// render only writes bytes. Writing them to disk and starting EVerest
// belong to the backend package.
package render
