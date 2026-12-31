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

	got := mqtt.APITopic(mqtt.OCPPConsumerAPI, "ocpp_api",
		mqtt.ModuleToEverest, "connect")
	want := "everest_api/1/ocpp_consumer/ocpp_api/m2e/connect"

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
	fmt.Println(mqtt.APITopic(mqtt.EvseManagerConsumerAPI, "evse_api_1",
		mqtt.EverestToModule, "session_event"))
	fmt.Println(mqtt.APITopic(mqtt.AuthTokenProviderAPI, "token_api",
		mqtt.ModuleToEverest, "provided_token"))
	// Output:
	// everest_api/1/evse_manager_consumer/evse_api_1/e2m/session_event
	// everest_api/1/auth_token_provider/token_api/m2e/provided_token
}

func ExampleBoardErrorTopic() {
	const first = 1

	fmt.Println(mqtt.BoardErrorTopic(first))
	// Output: everest_external/nodered/1/carsim/error
}

func ExampleModuleErrorTopic() {
	fmt.Println(mqtt.ModuleErrorTopic("evse_1", "powermeter",
		"powermeter/VendorError"))
	// Output:
	// everest/modules/evse_1/impl/powermeter/error/powermeter/VendorError
}
