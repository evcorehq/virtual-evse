// SPDX-License-Identifier: MIT

// Package machine reads how busy the machine is that runs the stations, and
// says how many more stations it can take (ADR 0016).
//
// The machine is the one that runs the containers. With Docker Desktop that
// is its virtual machine, not the laptop around it. [Meter] therefore reads
// the text of /proc/stat and /proc/meminfo with a function of the caller.
package machine
