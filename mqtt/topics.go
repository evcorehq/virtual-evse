// SPDX-License-Identifier: MIT

package mqtt

import (
	"strconv"
	"strings"
)

// Direction is the direction of a versioned EVerest API topic.
type Direction string

// The two directions of the versioned EVerest API.
const (
	// EverestToModule is a message from EVerest to the API client.
	EverestToModule Direction = "e2m"
	// ModuleToEverest is a message from the API client to EVerest.
	ModuleToEverest Direction = "m2e"
)

// CarCommand is a command topic of the simulated car.
type CarCommand string

// The command topics of the simulated car (EvManager,
// car_simulatorImpl.cpp, everest-core 2026.10.0).
const (
	CarEnable                 CarCommand = "enable"
	CarExecuteChargingSession CarCommand = "execute_charging_session"
	CarModifyChargingSession  CarCommand = "modify_charging_session"
)

// separator separates the levels of an MQTT topic.
const separator = "/"

// APITopic returns the topic of a versioned EVerest API message, for
// example everest_api/1/evse_manager_consumer_API/evse_api_1/e2m/session.
func APITopic(apiType, moduleID string, dir Direction, name string) string {
	return strings.Join([]string{
		"everest_api", "1", apiType, moduleID, string(dir), name,
	}, separator)
}

// CarTopic returns the command topic of the simulated car on a connector,
// for example everest_external/nodered/1/carsim/cmd/enable.
func CarTopic(connectorID int, cmd CarCommand) string {
	return "everest_external/nodered/" + strconv.Itoa(connectorID) +
		"/carsim/cmd/" + string(cmd)
}
