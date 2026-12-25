// SPDX-License-Identifier: MIT

// Package container runs each charging station in a container of its own
// (ADR 0015).
//
// A [Station] starts one container from the virtual-evse image. The image
// runs "vevse serve", so the station is driven over the same gRPC API that
// Octane and the CLI use (proto/vevse/v1/station.proto). Nothing in the
// image knows that it is part of a fleet.
//
// The API of a container is published on a free port of 127.0.0.1. The
// station folder on this host is mounted into the container, so the OCPP
// log and the databases of EVerest stay when the container is gone.
//
// Containers carry the label [LabelDataDir]. [Sweep] uses it to remove what
// a server that crashed left behind.
package container
