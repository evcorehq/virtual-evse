// SPDX-License-Identifier: MIT

package render

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"text/template"
	"unicode"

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

// OCPPLogDir is the folder, inside the station folder, where EVerest writes
// the log of every OCPP message it sends and receives (OCPPmulti
// MessageLogPath). Each connection starts a new log file there.
const OCPPLogDir = "ocpp-logs"

// ErrInvalidDir is the error Render wraps when the station folder is not
// an absolute path, or holds a character that the quoted YAML values of
// the manager configuration cannot hold as is: a double quote, a backslash
// or a control character.
var ErrInvalidDir = errors.New("render: invalid station folder")

// ocpp16BaseConfig is the libocpp 1.6 configuration that OCPPmulti
// migrates into its device model on first start, before it applies
// [OCPP16File] on top. A relative path is read from EVerest's
// share/everest/modules/OCPP folder. config.json passes the 1.6 schema;
// config-docker.json does not in 2026.10.0 (docs/upstream.md).
const ocpp16BaseConfig = "config.json"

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
//
// dir is the station folder as EVerest sees it: an absolute path that EVerest
// can write to. The files name it, because EVerest reads [OCPP16File] there
// and keeps the station's OCPP databases and [OCPPLogDir] in it. When EVerest
// runs in a container, dir is the path inside the container, not the host
// folder. Either way, a new host folder starts a new station; the path EVerest
// sees can stay the same.
func Render(prof profile.Profile, dir string) (Files, error) {
	err := prof.Validate()
	if err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}

	if !validDir(dir) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidDir, dir)
	}

	files := Files{}

	manager, err := renderManager(prof, path.Clean(dir))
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
	UserConfigPath        string
	Dir                   string
}

// Ampere values carry one decimal, as in the upstream configs.
const (
	ampereDecimals = 1
	ampereBits     = 64
)

func formatAmpere(ampere float64) string {
	return strconv.FormatFloat(ampere, 'f', ampereDecimals, ampereBits)
}

// noInterval leaves the meter values to the base configuration, which sends
// none during a transaction.
const noInterval = 0

// firstEVSE is the number of the first EVSE.
const firstEVSE = 1

// gridLimit is the fuse limit of the grid connection point: every EVSE at
// its maximum current.
func gridLimit(prof profile.Profile) string {
	return formatAmpere(prof.MaxCurrentA * float64(prof.EVSEs))
}

func renderManager(prof profile.Profile, dir string) ([]byte, error) {
	data := managerData{
		EVSEs:                 prof.EVSEs,
		EVSEList:              make([]int, prof.EVSEs),
		ConnectorType:         prof.ConnectorType,
		MaxCurrentA:           formatAmpere(prof.MaxCurrentA),
		GridLimitA:            gridLimit(prof),
		Mode:                  modeOnly2,
		ChargePointConfigPath: "",
		UserConfigPath:        "",
		Dir:                   dir,
	}

	// EVerest numbers EVSEs from 1.
	for index := range data.EVSEList {
		data.EVSEList[index] = index + firstEVSE
	}

	if prof.OCPPVersion == profile.OCPP16 {
		data.Mode = modeOnly16
		data.ChargePointConfigPath = ocpp16BaseConfig
		data.UserConfigPath = path.Join(dir, OCPP16File)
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

// renderOCPP16 returns the libocpp 1.6 user configuration: the keys that
// differ from the base configuration, with the profile's values. OCPPmulti
// merges it over the base as a JSON merge patch (RFC 7396).
func renderOCPP16(prof profile.Profile) ([]byte, error) {
	security := map[string]any{
		"SecurityProfile": prof.SecurityProfile,
	}
	if prof.BasicAuthPassword != "" {
		security["AuthorizationKey"] = prof.BasicAuthPassword
	}

	core := map[string]any{
		"NumberOfConnectors": prof.EVSEs,
		"SupportedFeatureProfiles": "Core,FirmwareManagement," +
			"RemoteTrigger,Reservation,LocalAuthListManagement," +
			"SmartCharging",
	}
	if prof.MeterInterval > noInterval {
		core["MeterValueSampleInterval"] = int(prof.MeterInterval.Seconds())
	}

	config := map[string]any{
		"Internal": map[string]any{
			"ChargePointId":         prof.StationID,
			"CentralSystemURI":      baseURL(prof),
			"ChargeBoxSerialNumber": prof.StationID,
			"ChargePointModel":      prof.Model,
			"ChargePointVendor":     prof.Vendor,
			"FirmwareVersion":       prof.FirmwareVersion,
			// The base config.json logs no message; "log" writes them as
			// text to [OCPPLogDir].
			"LogMessagesFormat": []string{"log"},
		},
		"Core":     core,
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

// validDir reports whether dir is absolute and can stand in a YAML double
// quoted scalar as is.
func validDir(dir string) bool {
	if !path.IsAbs(dir) {
		return false
	}

	for _, r := range dir {
		if r == '"' || r == '\\' || unicode.IsControl(r) {
			return false
		}
	}

	return true
}
