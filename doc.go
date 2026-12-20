// Package virtualevse runs a virtual charging station: the upstream EVerest
// stack with simulated hardware, driven through a Go station API.
//
// The work lives in sub-packages: [github.com/evcorehq/virtual-evse/profile]
// describes a station, [github.com/evcorehq/virtual-evse/render] turns it
// into EVerest configuration files, [github.com/evcorehq/virtual-evse/backend]
// starts and stops EVerest, and [github.com/evcorehq/virtual-evse/mqtt]
// names the EVerest MQTT topics. This root package holds no code.
//
// docs/design.md describes the parts, and docs/roadmap.md the phases.
package virtualevse
