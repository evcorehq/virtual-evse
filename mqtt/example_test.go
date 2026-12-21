//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package mqtt_test

import (
	"fmt"

	"github.com/evcorehq/virtual-evse/mqtt"
)

func ExampleMatch() {
	const filter = "everest_api/1/evse_manager_consumer/+/e2m/#"

	fmt.Println(mqtt.Match(filter,
		"everest_api/1/evse_manager_consumer/evse_1/e2m/session_event"))
	fmt.Println(mqtt.Match(filter,
		"everest_api/1/auth_token_provider/token/m2e/provided_token"))
	// Output:
	// true
	// false
}
