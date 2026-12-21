//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package mqtt_test

import (
	"fmt"
	"testing"

	"github.com/evcorehq/virtual-evse/mqtt"
)

func TestAPITopic(t *testing.T) {
	t.Parallel()

	got := mqtt.APITopic("ocpp_consumer_API", "ocpp_api",
		mqtt.ModuleToEverest, "connect")
	want := "everest_api/1/ocpp_consumer_API/ocpp_api/m2e/connect"

	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func ExampleCarTopic() {
	const first, second = 1, 2

	fmt.Println(mqtt.CarTopic(first, mqtt.CarEnable))
	fmt.Println(mqtt.CarTopic(second, mqtt.CarExecuteChargingSession))
	fmt.Println(mqtt.CarTopic(first, mqtt.CarModifyChargingSession))
	// Output:
	// everest_external/nodered/1/carsim/cmd/enable
	// everest_external/nodered/2/carsim/cmd/execute_charging_session
	// everest_external/nodered/1/carsim/cmd/modify_charging_session
}

func ExampleAPITopic() {
	fmt.Println(mqtt.APITopic("evse_manager_consumer_API", "evse_api_1",
		mqtt.EverestToModule, "session_event"))
	// Output:
	// everest_api/1/evse_manager_consumer_API/evse_api_1/e2m/session_event
}
