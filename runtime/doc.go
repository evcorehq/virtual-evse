// SPDX-License-Identifier: MIT

// Package runtime starts and stops the EVerest stack of a station.
//
// A [Backend] runs one station. This package has the docker backend
// ([Docker]), which runs one container per station from the virtual-evse
// image (ADR 0005). The process backend, which runs EVerest and the broker
// as child processes, comes with the image in roadmap phase 3.
//
// The roadmap names the package runtime. Inside this module, import the
// standard library runtime package under another name if both are needed.
package runtime
