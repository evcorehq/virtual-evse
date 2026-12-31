//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package render_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/internal/testcert"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/render"
)

const (
	stationID   = "cp001"
	password    = "0123456789abcdef"
	vendor      = "evcore"
	firmware    = "0.1"
	connector   = "cType2"
	csmsURL     = "ws://localhost:8081"
	wantURL     = csmsURL + "/"
	maxCurrentA = 16
	twoEVSEs    = 2
	internal    = "Internal"
	twoFiles    = 2
	oneEVSE     = 1
	oneProfile  = 1
	noEVSE      = 0
	noInterval  = 0
	first       = 0
	stationDir  = "/var/lib/vevse/cp001"

	chargerModel = "virtual-evse"
)

func station(version profile.Version, evses int) profile.Profile {
	return profile.Profile{
		OCPPVersion:       version,
		StationID:         stationID,
		CSMSURL:           csmsURL,
		SecurityProfile:   profile.SecurityProfileBasic,
		BasicAuthPassword: password,
		EVSEs:             evses,
		ConnectorType:     connector,
		MaxCurrentA:       maxCurrentA,
		Phases:            profile.ThreePhases,
		DCPowerW:          noEVSE,
		DCVoltageV:        noEVSE,
		Vendor:            vendor,
		Model:             chargerModel,
		FirmwareVersion:   firmware,
		MeterInterval:     noInterval,
		CSMSRootCA:        "",
		Certificate:       "",
		CertificateKey:    "",
		OrganizationName:  "",
		CountryName:       "",
	}
}

func mustRender(t *testing.T, prof profile.Profile) render.Files {
	t.Helper()

	files, err := render.Render(prof, stationDir)
	if err != nil {
		t.Fatal(err)
	}

	return files
}

func TestRender_invalidProfile(t *testing.T) {
	t.Parallel()

	_, err := render.Render(station(profile.OCPP16, noEVSE), stationDir)
	if !errors.Is(err, profile.ErrInvalidProfile) {
		t.Fatalf("got %v, want ErrInvalidProfile", err)
	}
}

func TestRender_invalidDir(t *testing.T) {
	t.Parallel()

	for _, dir := range []string{
		"", "station", "./cp001",
		`/var/lib/"cp001"`, `/var/lib\cp001`, "/var/lib/cp\n001",
	} {
		_, err := render.Render(station(profile.OCPP16, oneEVSE), dir)
		if !errors.Is(err, render.ErrInvalidDir) {
			t.Errorf("%q: got %v, want ErrInvalidDir", dir, err)
		}
	}
}

func TestRender_files(t *testing.T) {
	t.Parallel()

	cases := map[profile.Version]string{
		profile.OCPP16:  render.OCPP16File,
		profile.OCPP201: render.DeviceModelFile,
		profile.OCPP21:  render.DeviceModelFile,
	}
	for version, settings := range cases {
		files := mustRender(t, station(version, oneEVSE))
		_, hasManager := files[render.ManagerFile]
		_, hasSettings := files[settings]

		if len(files) != twoFiles || !hasManager || !hasSettings {
			t.Errorf("%s: files %v, want %s and %s",
				version, files, render.ManagerFile, settings)
		}
	}
}

func assertContains(t *testing.T, text string, wants ...string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
}

func TestRender_manager16(t *testing.T) {
	t.Parallel()

	files := mustRender(t, station(profile.OCPP16, twoEVSEs))
	manager := string(files[render.ManagerFile])

	assertContains(t, manager,
		"Mode: Only1.6",
		"EnableLegacyConfigMigration: true",
		"ChargePointConfigPath: config.json",
		`UserConfigPath: "/var/lib/vevse/cp001/ocpp16.json"`,
		`DatabasePath: "/var/lib/vevse/cp001/ocpp16"`,
		`DeviceModelDatabasePath: "/var/lib/vevse/cp001/device_model_`+
			`storage.db"`,
		"ResetStopDelay: 2",
		`MessageLogPath: "/var/lib/vevse/cp001/`+render.OCPPLogDir+`"`,
		"evse_manager_1:",
		"evse_manager_2:",
		"token_api:",
		"module: auth_token_provider_API",
		"evse_api_1:",
		"evse_api_2:",
		`connector_type: "cType2"`,
		"fuse_limit_A: 16.0",
		"fuse_limit_A: 32.0",
	)

	if strings.Contains(manager, "evse_manager_3:") {
		t.Error("manager config has a third EVSE")
	}
}

// EVerest keeps the reason of a boot in its store. Without it the station
// says PowerUp after a Reset, not RemoteReset or ScheduledReset
// (BootReasonEnumType of OCPP 2.0.1 and 2.1 Part 2).
func TestRender_bootReason(t *testing.T) {
	t.Parallel()

	files := mustRender(t, station(profile.OCPP201, oneEVSE))

	assertContains(t, string(files[render.ManagerFile]), `
  system:
    module: System
    connections:
      store:
        - module_id: persistent_store
`)
}

func TestRender_manager21(t *testing.T) {
	t.Parallel()

	files := mustRender(t, station(profile.OCPP21, oneEVSE))
	manager := string(files[render.ManagerFile])

	assertContains(t, manager,
		"Mode: Only2",
		`CoreDatabasePath: "/var/lib/vevse/cp001/ocpp201"`,
		`MessageLogPath: "/var/lib/vevse/cp001/`+render.OCPPLogDir+`"`,
		"token_api:",
		"evse_api_1:",
	)

	for _, key := range []string{"ChargePointConfigPath", "UserConfigPath"} {
		if strings.Contains(manager, key) {
			t.Errorf("2.1 manager config names %s", key)
		}
	}
}

func decode(t *testing.T, data []byte) map[string]map[string]any {
	t.Helper()

	var out map[string]map[string]any

	err := json.Unmarshal(data, &out)
	if err != nil {
		t.Fatal(err)
	}

	return out
}

func TestRender_ocpp16LogsMessages(t *testing.T) {
	t.Parallel()

	files := mustRender(t, station(profile.OCPP16, oneEVSE))
	config := decode(t, files[render.OCPP16File])

	got := fmt.Sprint(config[internal]["LogMessagesFormat"])
	if got != "[log]" {
		t.Errorf("Internal.LogMessagesFormat = %s, want [log]", got)
	}
}

func TestRender_ocpp16(t *testing.T) {
	t.Parallel()

	files := mustRender(t, station(profile.OCPP16, oneEVSE))
	config := decode(t, files[render.OCPP16File])

	checks := []struct {
		section, key string
		want         any
	}{
		{internal, "ChargePointId", stationID},
		// Without a scheme, so that the CSMS can raise the profile.
		{internal, "CentralSystemURI", "localhost:8081/"},
		{internal, "ChargePointVendor", vendor},
		{internal, "ChargePointModel", chargerModel},
		{internal, "FirmwareVersion", firmware},
		{"Security", "AuthorizationKey", password},
		{"Security", "SecurityProfile", float64(profile.SecurityProfileBasic)},
		{"Core", "NumberOfConnectors", float64(oneEVSE)},
	}
	for _, check := range checks {
		got := config[check.section][check.key]
		if got != check.want {
			t.Errorf("%s.%s = %v, want %v",
				check.section, check.key, got, check.want)
		}
	}
}

func TestRender_meterInterval(t *testing.T) {
	t.Parallel()

	const (
		core     = "Core"
		key      = "MeterValueSampleInterval"
		interval = 60
	)

	prof := station(profile.OCPP16, oneEVSE)

	config := decode(t, mustRender(t, prof)[render.OCPP16File])
	if got, set := config[core][key]; set {
		t.Errorf("without an interval: %s = %v, want none", key, got)
	}

	prof.MeterInterval = interval * time.Second

	config = decode(t, mustRender(t, prof)[render.OCPP16File])
	if got := config[core][key]; got != float64(interval) {
		t.Errorf("%s = %v, want %d", key, got, interval)
	}
}

func TestRender_meterInterval2(t *testing.T) {
	t.Parallel()

	const interval = 60

	for _, version := range []profile.Version{
		profile.OCPP201, profile.OCPP21,
	} {
		// EVerest's own default is 120, so zero has to be there.
		for _, seconds := range []int{noInterval, interval} {
			prof := station(version, oneEVSE)
			prof.MeterInterval = time.Duration(seconds) * time.Second

			got := mustModel(t, prof).
				Variables["SampledDataCtrlr"]["TxUpdatedInterval"]
			if got != float64(seconds) {
				t.Errorf("%s: interval = %v, want %d", version, got, seconds)
			}
		}
	}
}

// model is the content of the device model file.
type model struct {
	Variables map[string]map[string]any `json:"variables"`
	EVSEs     int                       `json:"evses"`
}

func mustModel(t *testing.T, prof profile.Profile) model {
	t.Helper()

	var got model

	err := json.Unmarshal(mustRender(t, prof)[render.DeviceModelFile], &got)
	if err != nil {
		t.Fatal(err)
	}

	return got
}

type (
	// connection is the only entry of NetworkConnectionProfiles.
	connection struct {
		Data connectionData `json:"connectionData"`
	}

	connectionData struct {
		Version  string `json:"ocppVersion"`
		URL      string `json:"ocppCsmsUrl"`
		Security int    `json:"securityProfile"`
	}
)

func checkDeviceModel(t *testing.T, version profile.Version, sub, enum string) {
	t.Helper()

	got := mustModel(t, station(version, oneEVSE))
	if got.EVSEs != oneEVSE {
		t.Errorf("%s: evses = %d", version, got.EVSEs)
	}

	for name, want := range map[string]any{
		"InternalCtrlr.SupportedOcppVersions": sub,
		"InternalCtrlr.ChargePointVendor":     vendor,
		"InternalCtrlr.ChargePointModel":      chargerModel,
		"InternalCtrlr.FirmwareVersion":       firmware,
		"Connector.ConnectorType":             connector,
		"EVSE.AllowReset":                     false, // B11.FR.09
		"SecurityCtrlr.SecurityProfile": float64(
			profile.SecurityProfileBasic),
		"InternalCtrlr.AllowSecurityLevelZeroConnections": false,
		"InternalCtrlr.ResumeTransactionsOnBoot":          true,
		"SecurityCtrlr.Identity":                          stationID,
		"SecurityCtrlr.BasicAuthPassword":                 password,
	} {
		component, variable, _ := strings.Cut(name, ".")
		if got.Variables[component][variable] != want {
			t.Errorf("%s: %s = %v, want %v",
				version, name, got.Variables[component][variable], want)
		}
	}

	checkConnection(t, got, connectionData{
		Version: enum, URL: wantURL, Security: profile.SecurityProfileBasic,
	})
}

func checkConnection(t *testing.T, got model, want connectionData) {
	t.Helper()

	var connections []connection

	text := fmt.Sprint(
		got.Variables["InternalCtrlr"]["NetworkConnectionProfiles"],
	)

	err := json.Unmarshal([]byte(text), &connections)
	if err != nil || len(connections) != oneProfile {
		t.Fatalf("NetworkConnectionProfiles = %s: %v", text, err)
	}

	if data := connections[first].Data; data != want {
		t.Errorf("connectionData = %v, want %v", data, want)
	}
}

func TestRender_deviceModel201(t *testing.T) {
	t.Parallel()

	checkDeviceModel(t, profile.OCPP201, "ocpp2.0.1", "OCPP20")
}

func TestRender_deviceModel21(t *testing.T) {
	t.Parallel()

	checkDeviceModel(t, profile.OCPP21, "ocpp2.1", "OCPP21")
}

// A password that the security profile does not use stays out of the files.
func TestRender_password(t *testing.T) {
	t.Parallel()

	const (
		plain  = "ws://localhost/"
		secure = "wss://localhost/"
	)

	client := testcert.New(t, testcert.Plain)

	for security, test := range map[int]struct {
		csmsURL string
		has     bool
	}{
		profile.SecurityProfileNone:  {plain, false},
		profile.SecurityProfileBasic: {plain, true},
		profile.SecurityProfileTLS:   {secure, true},
		profile.SecurityProfileMTLS:  {secure, false},
	} {
		for version, settings := range settingsFiles() {
			prof := station(version, oneEVSE)
			prof.SecurityProfile = security
			prof.CSMSURL = test.csmsURL
			prof.Certificate = client.Certificate
			prof.CertificateKey = client.Key

			text := string(mustRender(t, prof)[settings])
			if strings.Contains(text, password) != test.has {
				t.Errorf("%s, security profile %d: %s", version, security,
					text)
			}
		}
	}
}

// EVerest writes the certificates of the CSMS there, so Render gives only the
// paths. A station with a root of its own trusts no other.
func TestRender_certificates(t *testing.T) {
	t.Parallel()

	root := testcert.New(t, testcert.Plain)

	for version, settings := range settingsFiles() {
		for text, want := range map[string]string{
			"":               `"UseSslDefaultVerifyPaths": true`,
			root.Certificate: `"UseSslDefaultVerifyPaths": false`,
		} {
			prof := station(version, oneEVSE)
			prof.CSMSRootCA = text

			files := mustRender(t, prof)
			wantText(t, files[settings], want)
			wantText(t, files[render.ManagerFile],
				`csms_ca_bundle: "/var/lib/vevse/cp001/certs/csms-root.pem"`)
			wantText(t, files[render.ManagerFile], `csms_leaf_cert_directory: `+
				`"/var/lib/vevse/cp001/certs/station"`)
			wantText(t, files[render.ManagerFile], `csms_leaf_key_directory: `+
				`"/var/lib/vevse/cp001/certs/station"`)
		}
	}
}

// Without the names a certificate request fails (docs/upstream.md).
func TestRender_certificateNames(t *testing.T) {
	t.Parallel()

	const organization, country = "evcore", "ES"

	for _, test := range []struct {
		version profile.Version
		name    string // the section and the key
		want    string
	}{
		{profile.OCPP16, "Security.CpoName", organization},
		{profile.OCPP16, "Internal.SeccLeafSubjectCountry", country},
		{profile.OCPP21, "SecurityCtrlr.OrganizationName", organization},
		{profile.OCPP21, "ISO15118Ctrlr.CountryName", country},
	} {
		prof := station(test.version, oneEVSE)

		got := settingOf(t, prof, test.name)
		if got != nil {
			t.Errorf("%s: %s is %v by default", test.version, test.name, got)
		}

		prof.OrganizationName, prof.CountryName = organization, country

		got = settingOf(t, prof, test.name)
		if got != test.want {
			t.Errorf("%s: %s is %v", test.version, test.name, got)
		}
	}

	// The variables are in the components of EVerest.
	prof := station(profile.OCPP21, oneEVSE)
	prof.OrganizationName, prof.CountryName = organization, country

	_, err := render.ComponentConfig(
		mustRender(t, prof)[render.DeviceModelFile], everestBase())
	if err != nil {
		t.Error(err)
	}
}

// settingOf returns a setting by its section and key, or nil without it.
func settingOf(t *testing.T, prof profile.Profile, name string) any {
	t.Helper()

	section, key, _ := strings.Cut(name, ".")
	if prof.OCPPVersion == profile.OCPP16 {
		return decode(t, mustRender(t, prof)[render.OCPP16File])[section][key]
	}

	return mustModel(t, prof).Variables[section][key]
}

func wantText(t *testing.T, file []byte, want string) {
	t.Helper()

	if !strings.Contains(string(file), want) {
		t.Errorf("no %s in\n%s", want, file)
	}
}

// settingsFiles returns the file with the OCPP settings, by version.
func settingsFiles() map[profile.Version]string {
	return map[profile.Version]string{
		profile.OCPP16: render.OCPP16File,
		profile.OCPP21: render.DeviceModelFile,
	}
}

// A CSMS refuses the BootNotification of a station whose serial number is too
// long. Its identity can have 48 characters.
func TestRender_longIdentity(t *testing.T) {
	t.Parallel()

	const (
		identity = "a-station-with-the-longest-identity-of-48-letters"
		longest  = 48
		serial   = `"ChargeBoxSerialNumber": "a-station-with-the-longes"`
	)

	for version, settings := range settingsFiles() {
		prof := station(version, oneEVSE)
		prof.StationID = identity[:longest]

		text := string(mustRender(t, prof)[settings])
		assertContains(t, text, serial, strconv.Quote(prof.StationID))
	}
}

// A charger with one phase and a high current gets both from every part of
// EVerest that limits the current.
func TestRender_hardware(t *testing.T) {
	t.Parallel()

	const (
		highA, tooHighA    = 63, 100
		highW, mostW       = 14490, 55200
		pilotA             = 80
		limitA, limitW     = "LimitAmps", "LimitWatts"
		phases, threeLines = "NumberPhases", "phase_count: 3"
	)

	prof := station(profile.OCPP16, oneEVSE)
	prof.MaxCurrentA, prof.Phases = highA, profile.SinglePhase

	files := mustRender(t, prof)
	assertContains(t, string(files[render.ManagerFile]),
		"max_current_A_import: 63.0", "slice_ampere: 0.8",
		"fuse_limit_A: 63.0\n      phase_count: 1\n")

	want := map[string]int{limitA: highA, limitW: highW, phases: oneEVSE}
	checkLimits(t, decode(t, files[render.OCPP16File])[internal], want)

	// The control pilot offers a car no more than 80 A.
	prof.OCPPVersion = profile.OCPP21
	prof.MaxCurrentA, prof.Phases = tooHighA, noEVSE

	files = mustRender(t, prof)
	assertContains(t, string(files[render.ManagerFile]),
		"max_current_A_import: 80.0", "fuse_limit_A: 100.0\n      "+threeLines)

	want = map[string]int{
		limitA: pilotA, limitW: mostW, phases: profile.ThreePhases,
	}
	variables := mustModel(t, prof).Variables
	checkLimits(t, variables["SmartChargingCtrlr"], want)

	got := variables["ChargingStation"]["SupplyPhases"]
	if fmt.Sprint(got) != strconv.Itoa(profile.ThreePhases) {
		t.Errorf("SupplyPhases = %v, want 3", got)
	}
}

// A DC charger has a car that takes all its power, and a link for each EVSE.
func TestRender_dc(t *testing.T) {
	t.Parallel()

	const (
		watt, volt, amps  = 350_000, 1000, 500
		cityWatt, cityAmp = 50_000, 125
		cityVolt          = 500
		gridAmps          = 508
		oddAmp            = 100.1
	)

	prof := station(profile.OCPP21, twoEVSEs)
	if links := render.Links(prof); links != nil {
		t.Errorf("an AC charger has the links %v", links)
	}

	prof.DCPowerW, prof.DCVoltageV, prof.MaxCurrentA = watt, volt, amps

	want := []string{"vevse-car1", "vevse-car2"}
	if links := render.Links(prof); !slices.Equal(links, want) {
		t.Errorf("got the links %v, want %v", links, want)
	}

	assertContains(t, string(mustRender(t, prof)[render.ManagerFile]),
		"for 2 DC EVSE(s)", "charge_mode: DC", "device: vevse-car2",
		"max_power: 350000", "max_voltage: 1000", "max_current: 500",
		"dc_target_voltage: 800", "dc_target_current: 438",
		"max_current_A_import: 563.6", "slice_watt: 4375",
		"fuse_limit_A: 1127.2",
		"  slac_1:\n", "module_id: slac_1\n          implementation_id: ev\n",
		"  slac_2:\n", "module_id: slac_2\n          implementation_id: ev\n",
		"module_id: slac_1\n          implementation_id: evse\n",
		"module_id: slac_2\n          implementation_id: evse\n")

	limits := map[string]int{
		"LimitAmps": gridAmps, "LimitWatts": watt,
	}
	checkLimits(t, mustModel(t, prof).Variables["SmartChargingCtrlr"], limits)

	prof.OCPPVersion = profile.OCPP16
	prof.DCPowerW, prof.DCVoltageV = cityWatt, cityVolt
	prof.MaxCurrentA = oddAmp

	assertContains(t, string(mustRender(t, prof)[render.ManagerFile]),
		"max_current: 100.1\n", "nominal_max_current: 100.1\n")

	prof.MaxCurrentA = cityAmp

	assertContains(t, string(mustRender(t, prof)[render.OCPP16File]),
		`"Power,Current"`)

	assertContains(t, string(mustRender(t, prof)[render.ManagerFile]),
		"dc_target_voltage: 400", "dc_target_current: 125",
		"slice_watt: 625")
}

func checkLimits(t *testing.T, got map[string]any, want map[string]int) {
	t.Helper()

	for name, value := range want {
		name = "CompositeScheduleDefault" + name
		if fmt.Sprint(got[name]) != strconv.Itoa(value) {
			t.Errorf("%s = %v, want %d", name, got[name], value)
		}
	}
}
