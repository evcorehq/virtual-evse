// SPDX-License-Identifier: MIT

// Package backend starts and stops the EVerest stack of a station.
//
// [Runtime] is the interface that runs one station. This package has the
// docker backend ([Docker]), which runs one container per station from the
// virtual-evse image (ADR 0005). The process backend, which runs EVerest
// and the broker as child processes, comes with the image in roadmap
// phase 3.
package backend
