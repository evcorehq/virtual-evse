// SPDX-License-Identifier: MIT

package render

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"text/template"

	"github.com/evcorehq/virtual-evse/profile"
)

// The file names in [Files].
const (
	// ManagerFile is the EVerest manager configuration.
	ManagerFile = "config.yaml"
	// OCPP16File is the libocpp 1.6 JSON configuration (OCPP 1.6 only).
	OCPP16File = "ocpp16.json"
	// DeviceModelFile holds the device model variables to set (OCPP 2.0.1
	// and 2.1 only).
	DeviceModelFile = "device-model.json"
)

// OCPPmulti modes (OCPPmulti manifest, everest-core 2026.10.0).
const (
	modeOnly16 = "Only1.6"
	modeOnly2  = "Only2"
)

// messageTimeoutS is the messageTimeout of the network connection profile,
// in seconds: the guideline of OCPP 2.0.1 and 2.1 Part 2 (OCPPCommCtrlr).
const messageTimeoutS = 30

// configurationSlot is the slot of the only network connection profile.
const configurationSlot = 1

// managerTemplate is the source of the manager configuration.
//
//go:embed templates/manager.yaml.tmpl
var managerTemplate string

// Files maps a file name to its content.
type Files map[string][]byte

// Render validates the profile and returns the files EVerest needs for it:
// [ManagerFile], and [OCPP16File] or [DeviceModelFile].
func Render(prof profile.Profile) (Files, error) {
	err := prof.Validate()
	if err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}

	files := Files{}

	manager, err := renderManager(prof)
	if err != nil {
		return nil, err
	}

	files[ManagerFile] = manager

	if prof.OCPPVersion == profile.OCPP16 {
		files[OCPP16File], err = renderOCPP16(prof)
	} else {
		files[DeviceModelFile], err = renderDeviceModel(prof)
	}

	if err != nil {
		return nil, err
	}

	return files, nil
}

type managerData struct {
	EVSEs                 int
	EVSEList              []int
	ConnectorType         string
	MaxCurrentA           string
	GridLimitA            string
	Mode                  string
	ChargePointConfigPath string
}

// Ampere values carry one decimal, as in the upstream configs.
const (
	ampereDecimals = 1
	ampereBits     = 64
)

func formatAmpere(ampere float64) string {
	return strconv.FormatFloat(ampere, 'f', ampereDecimals, ampereBits)
}

// firstEVSE is the number of the first EVSE.
const firstEVSE = 1

// gridLimit is the fuse limit of the grid connection point: every EVSE at
// its maximum current.
func gridLimit(prof profile.Profile) string {
	return formatAmpere(prof.MaxCurrentA * float64(prof.EVSEs))
}

func renderManager(prof profile.Profile) ([]byte, error) {
	data := managerData{
		EVSEs:                 prof.EVSEs,
		EVSEList:              make([]int, prof.EVSEs),
		ConnectorType:         prof.ConnectorType,
		MaxCurrentA:           formatAmpere(prof.MaxCurrentA),
		GridLimitA:            gridLimit(prof),
		Mode:                  modeOnly2,
		ChargePointConfigPath: "",
	}

	// EVerest numbers EVSEs from 1.
	for index := range data.EVSEList {
		data.EVSEList[index] = index + firstEVSE
	}

	if prof.OCPPVersion == profile.OCPP16 {
		data.Mode = modeOnly16
		data.ChargePointConfigPath = OCPP16File
	}

	tmpl, err := template.New(ManagerFile).Parse(managerTemplate)
	if err != nil {
		return nil, fmt.Errorf("render manager: %w", err)
	}

	var buf bytes.Buffer

	err = tmpl.Execute(&buf, data)
	if err != nil {
		return nil, fmt.Errorf("render manager: %w", err)
	}

	return buf.Bytes(), nil
}

// baseURL returns the CSMS URL with exactly one trailing slash. libocpp adds
// the station identity after it.
func baseURL(prof profile.Profile) string {
	return strings.TrimRight(prof.CSMSURL, "/") + "/"
}

// renderOCPP16 returns the libocpp 1.6 configuration: the sections and keys
// of lib/everest/ocpp/config/v16/config-docker.json in everest-core
// 2026.10.0, with the profile's values.
func renderOCPP16(prof profile.Profile) ([]byte, error) {
	security := map[string]any{
		"SecurityProfile": prof.SecurityProfile,
	}
	if prof.BasicAuthPassword != "" {
		security["AuthorizationKey"] = prof.BasicAuthPassword
	}

	config := map[string]any{
		"Internal": map[string]any{
			"ChargePointId":         prof.StationID,
			"CentralSystemURI":      baseURL(prof),
			"ChargeBoxSerialNumber": prof.StationID,
			"ChargePointModel":      prof.Model,
			"ChargePointVendor":     prof.Vendor,
			"FirmwareVersion":       prof.FirmwareVersion,
		},
		"Core": map[string]any{
			"NumberOfConnectors": prof.EVSEs,
			"SupportedFeatureProfiles": "Core,FirmwareManagement," +
				"RemoteTrigger,Reservation,LocalAuthListManagement," +
				"SmartCharging",
		},
		"Security": security,
	}

	return marshal(config)
}

// The OCPP version names of the network connection profile and of the
// WebSocket subprotocols (Part 4, section 3.1.2). OCPPVersionEnumType says
// OCPP20 for 2.0.1 (OCPP 2.0.1 Part 2, section 3.62) and OCPP21 for 2.1
// (OCPP 2.1 Part 2, section 3.73). Both specs say the field is ignored: the
// WebSocket handshake decides the version.
func versionEnum(version profile.Version) string {
	if version == profile.OCPP201 {
		return "OCPP20"
	}

	return "OCPP21"
}

func subprotocol(version profile.Version) string {
	if version == profile.OCPP201 {
		return "ocpp2.0.1"
	}

	return "ocpp2.1"
}

// renderDeviceModel returns the device model variables to set, by
// component and variable name.
func renderDeviceModel(prof profile.Profile) ([]byte, error) {
	connection := map[string]any{
		"configurationSlot": configurationSlot,
		"connectionData": map[string]any{
			"messageTimeout":  messageTimeoutS,
			"ocppCsmsUrl":     baseURL(prof),
			"ocppInterface":   "Wired0",
			"ocppTransport":   "JSON",
			"ocppVersion":     versionEnum(prof.OCPPVersion),
			"securityProfile": prof.SecurityProfile,
		},
	}

	security := map[string]any{
		"Identity":        prof.StationID,
		"SecurityProfile": prof.SecurityProfile,
	}
	if prof.BasicAuthPassword != "" {
		security["BasicAuthPassword"] = prof.BasicAuthPassword
	}

	model := map[string]any{
		"InternalCtrlr": map[string]any{
			"ChargePointId":             prof.StationID,
			"NetworkConnectionProfiles": []any{connection},
			"SupportedOcppVersions":     subprotocol(prof.OCPPVersion),
		},
		"SecurityCtrlr": security,
	}

	return marshal(model)
}

func marshal(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}

	return append(data, '\n'), nil
}
