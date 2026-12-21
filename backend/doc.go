// SPDX-License-Identifier: MIT

// Package backend starts and stops the EVerest stack of a station.
//
// [Runtime] is the interface that runs one station (ADR 0005). This
// package has two backends:
//
//   - [Docker] runs one container per station from the virtual-evse image.
//   - [Process] runs the MQTT broker and the EVerest manager as child
//     processes, on Linux with EVerest installed and inside the image. It
//     runs one station at a time, on the broker at [BrokerAddress].
package backend
