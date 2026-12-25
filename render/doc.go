// SPDX-License-Identifier: MIT

// Package render turns a station profile into the files EVerest reads.
//
// [Render] returns the manager configuration, a YAML file that lists the
// EVerest modules of one station and connects them, and the OCPP settings:
//
//   - OCPP 1.6: the libocpp 1.6 keys that differ from EVerest's base
//     configuration. OCPPmulti reads the base (ChargePointConfigPath),
//     merges this file over it (UserConfigPath) and migrates the result
//     into its device model on the station's first start
//     (EnableLegacyConfigMigration).
//   - OCPP 2.0.1 and 2.1: the device model variables that differ from the
//     EVerest defaults, such as the CSMS URL in NetworkConnectionProfiles
//     and the version in InternalCtrlr.SupportedOcppVersions
//     ([DeviceModelFile]). EVerest reads a folder with one file for each
//     component instead ([ComponentConfigDir]): [ComponentConfig] makes it
//     from this file and the folder of the EVerest installation.
//
// The manager template derives from the SIL configuration
// config-sil-ocpp-multi.yaml of EVerest everest-core 2026.10.0, so the
// rendered file keeps that file's Apache-2.0 header. Every upstream fact the
// templates rely on is listed in docs/upstream.md.
//
// The manager configuration also starts the versioned EVerest API modules
// that the station package drives: token_api (auth_token_provider_API, to
// present a token) and evse_api_N (evse_manager_consumer_API, for the
// session events of EVSE N).
//
// [Render] takes the station folder as EVerest sees it: the files go there,
// and EVerest keeps the station's OCPP databases there. When EVerest runs
// in a container, pass the path inside the container. A new host folder is a
// new station.
//
// render only writes bytes. Writing them to disk and starting EVerest
// belong to the backend package.
package render
