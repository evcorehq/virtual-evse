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

// The API types of the versioned EVerest API modules that virtual-evse
// uses. The topic uses the API name without the "_API" suffix of the
// module name: module auth_token_provider_API publishes under
// everest_api/1/auth_token_provider/ (EVerest docs, reference/EVerest_API,
// everest-core 2026.10.0).
//
//nolint:gosec // G101: an API name, not a credential
const (
	AuthTokenProviderAPI   = "auth_token_provider"
	EvseManagerConsumerAPI = "evse_manager_consumer"
	GenericErrorRaiserAPI  = "generic_error_raiser"
	OCPPConsumerAPI        = "ocpp_consumer"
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
// example everest_api/1/evse_manager_consumer/evse_api_1/e2m/session_event.
// apiType is one of the API type constants, such as
// [EvseManagerConsumerAPI]; moduleID is the module id in the EVerest
// configuration.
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

// BoardErrorTopic returns the topic on which the simulated power board of a
// connector takes its faults (YetiSimulator.cpp, everest-core 2026.10.0).
func BoardErrorTopic(connectorID int) string {
	return "everest_external/nodered/" + strconv.Itoa(connectorID) +
		"/carsim/error"
}

// ModuleErrorTopic returns the topic on which a module of EVerest tells the
// others about an error of one of its implementations. The error type has a
// slash in it, such as connector_lock/ConnectorLockFailedUnlock. The topic is
// internal to EVerest, so an upgrade can change it (docs/upstream.md).
func ModuleErrorTopic(moduleID, implementationID, errorType string) string {
	return strings.Join([]string{
		"everest", "modules", moduleID, "impl", implementationID, "error",
		errorType,
	}, separator)
}
