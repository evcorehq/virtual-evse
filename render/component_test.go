//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package render_test

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/render"
)

const (
	fileMode      = 0o600
	fileISO15118  = "standardized/ISO15118Ctrlr.json"
	fileInternal  = "standardized/InternalCtrlr.json"
	fileSmart     = "standardized/SmartChargingCtrlr.json"
	fileStation   = "standardized/ChargingStation.json"
	fileSampled   = "standardized/SampledDataCtrlr.json"
	fileSecurity  = "standardized/SecurityCtrlr.json"
	fileEVSE      = "custom/EVSE_1.json"
	fileConnector = "custom/Connector_1_1.json"
)

// everestBase returns a component config folder with the variables that
// Render sets.
func everestBase() fstest.MapFS {
	base := fstest.MapFS{}

	for name, content := range map[string]string{
		fileInternal: components("InternalCtrlr",
			"AllowSecurityLevelZeroConnections", "ChargeBoxSerialNumber",
			"ChargePointModel", "ChargePointVendor", "FirmwareVersion",
			"LogMessagesFormat", "NetworkConnectionProfiles",
			"ResumeTransactionsOnBoot", "SupportedOcppVersions",
			"UseSslDefaultVerifyPaths"),
		fileStation: components("ChargingStation", "SupplyPhases"),
		fileSmart: components("SmartChargingCtrlr",
			"CompositeScheduleDefaultLimitAmps",
			"CompositeScheduleDefaultLimitWatts",
			"CompositeScheduleDefaultNumberPhases"),
		fileSampled: components("SampledDataCtrlr", "TxUpdatedInterval"),
		fileSecurity: components("SecurityCtrlr",
			"Identity", "SecurityProfile", "BasicAuthPassword",
			"OrganizationName"),
		fileISO15118: components("ISO15118Ctrlr",
			"CountryName"),
		fileEVSE:             components("EVSE", "AllowReset"),
		"custom/EVSE_2.json": components("EVSE", "AllowReset"),
		fileConnector:        components("Connector", "ConnectorType"),
	} {
		base[name] = &fstest.MapFile{
			Data: []byte(
				content,
			),
			Mode:    fileMode,
			ModTime: time.Time{},
			Sys:     nil,
		}
	}

	return base
}

// components returns a component config file.
func components(name string, variables ...string) string {
	properties := map[string]any{}
	for _, variable := range variables {
		// The key can differ from the name of the variable.
		properties[name+variable] = map[string]any{
			"variable_name": variable,
			"attributes": []any{map[string]any{
				"type": "Actual", "value": "base",
			}},
		}
	}

	data, _ := json.Marshal(map[string]any{ //nolint:errchkjson // constants
		"name": name, "evse_id": oneEVSE, "properties": properties,
	})

	return string(data)
}

type (
	// componentFile is what the tests read of a component config file.
	componentFile struct {
		Properties map[string]property `json:"properties"`
		//nolint:tagliatelle // the name in EVerest
		EVSE int `json:"evse_id"`
	}

	property struct {
		Attributes []attribute `json:"attributes"`
	}

	attribute struct {
		Value any `json:"value"`
	}
)

func readComponent(t *testing.T, data []byte) componentFile {
	t.Helper()

	var read componentFile

	err := json.Unmarshal(data, &read)
	if err != nil {
		t.Fatal(err)
	}

	return read
}

func TestComponentConfig(t *testing.T) {
	t.Parallel()

	prof := station(profile.OCPP21, twoEVSEs)

	files, err := render.ComponentConfig(
		mustRender(t, prof)[render.DeviceModelFile], everestBase())
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		fileConnector, "custom/Connector_2_1.json", fileEVSE,
		"custom/EVSE_2.json", fileStation, fileISO15118, fileInternal,
		fileSampled, fileSecurity, fileSmart,
	}
	if got := slices.Sorted(maps.Keys(files)); !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}

	security := readComponent(t, files[fileSecurity])

	identity := security.Properties["SecurityCtrlrIdentity"].Attributes
	if identity[first].Value != stationID {
		t.Errorf("Identity = %v, want %s", identity[first].Value, stationID)
	}

	connector := readComponent(t, files["custom/Connector_2_1.json"])
	if connector.EVSE != twoEVSEs {
		t.Errorf("evse_id = %d, want 2", connector.EVSE)
	}

	kind := connector.Properties["ConnectorConnectorType"].Attributes
	if kind[first].Value != prof.ConnectorType {
		t.Errorf("ConnectorType = %v", kind[first].Value)
	}
}

func TestComponentConfig_doesNotFit(t *testing.T) {
	t.Parallel()

	without := func(name string) fstest.MapFS {
		base := everestBase()
		delete(base, name)

		return base
	}
	broken := everestBase()
	broken[fileInternal].Data = []byte("{")

	for name, test := range map[string]struct {
		base fstest.MapFS
		file string
	}{
		"no JSON":      {everestBase(), "{"},
		"no component": {everestBase(), `{"variables":{"Other":{"A":1}}}`},
		"no variable": {
			everestBase(), `{"variables":{"EVSE":{"A":1}},"evses":1}`,
		},
		"no EVSE":      {without(fileEVSE), `{"evses":1}`},
		"no connector": {without(fileConnector), `{"evses":1}`},
		"broken base":  {broken, `{}`},
	} {
		_, err := render.ComponentConfig([]byte(test.file), test.base)
		if !errors.Is(err, render.ErrDeviceModel) {
			t.Errorf("%s: error = %v, want ErrDeviceModel", name, err)
		}
	}
}
