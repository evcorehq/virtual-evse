// SPDX-License-Identifier: MIT

package render

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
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
	// and 2.1 only). [ComponentConfig] turns it into the files EVerest reads.
	DeviceModelFile = "device-model.json"
)

// OCPPLogDir is the folder, inside the station folder, where EVerest writes
// the log of every OCPP message it sends and receives (OCPPmulti
// MessageLogPath). Each connection starts a new log file there.
const OCPPLogDir = "ocpp-logs"

// DeviceModelDB is the database, inside the station folder, where EVerest
// keeps the device model of the station, with what the CSMS configured. EVerest
// reads the address of the CSMS, and every setting in [OCPP16File], only when
// it makes this database.
const DeviceModelDB = "device_model_storage.db"

// ComponentConfigDir is the folder, inside the station folder, where EVerest
// reads the device model of an OCPP 2.0.1 or 2.1 station (OCPPmulti
// DeviceModelConfigPath). Its files come from [ComponentConfig].
const ComponentConfigDir = "component_config"

// Where a station has its certificates, inside its folder. EVerest reads and
// writes them there, and writes also those that the CSMS installs. So
// [Render] returns none of them, and the caller puts those of the profile
// there before a start.
const (
	// CertificatesDir has everything about them.
	CertificatesDir = "certs"
	// CSMSRootFile has the roots that the station trusts for the CSMS.
	CSMSRootFile = CertificatesDir + "/csms-root.pem"
	// CertificateDir has the client certificates of the station, each with
	// its key in a file of the same name with the extension .key.
	CertificateDir = CertificatesDir + "/station"
)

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
		return nil, fmt.Errorf(wrapRender, err)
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
	Phases                int
	BoardLimitA           string
	SliceA                string
	Mode                  string
	ChargePointConfigPath string
	UserConfigPath        string
	DeviceModelConfigPath string
	DeviceModelDB         string
	Dir                   string
	CSMSRootFile          string
	CertificateDir        string
	DC                    *dcData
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

// fuse is the current per phase that an EVSE can take from the grid.
func fuse(prof profile.Profile) float64 {
	if prof.IsDC() {
		return dcGridA(prof)
	}

	return prof.MaxCurrentA
}

// gridLimit is the fuse limit of the grid connection point: every EVSE at
// its maximum current.
func gridLimit(prof profile.Profile) string {
	return formatAmpere(fuse(prof) * float64(prof.EVSEs))
}

// maxPilotA is the most current that the control pilot can offer to a car in
// AC charging (IEC 61851-1).
const maxPilotA = 80

// boardLimit is the current that the simulated power board allows. Its own
// default is 32 A.
func boardLimit(prof profile.Profile) float64 {
	if prof.IsDC() {
		return dcGridA(prof)
	}

	return math.Min(prof.MaxCurrentA, maxPilotA)
}

// The energy manager gives an EVSE its current in slices, at most 100 of them.
// With its default of half an ampere an EVSE gets no more than about 55 A.
const (
	leastSliceA = 0.5
	sliceCount  = 80
	tenth       = 10
)

// slice is the size of a slice, rounded up to a tenth of an ampere.
func slice(prof profile.Profile) float64 {
	return math.Max(leastSliceA,
		math.Ceil(boardLimit(prof)/sliceCount*tenth)/tenth)
}

func renderManager(prof profile.Profile, dir string) ([]byte, error) {
	data := managerData{
		EVSEs:                 prof.EVSEs,
		EVSEList:              make([]int, prof.EVSEs),
		ConnectorType:         prof.ConnectorType,
		MaxCurrentA:           formatAmpere(fuse(prof)),
		GridLimitA:            gridLimit(prof),
		Phases:                prof.PhaseCount(),
		BoardLimitA:           formatAmpere(boardLimit(prof)),
		SliceA:                formatAmpere(slice(prof)),
		Mode:                  modeOnly2,
		ChargePointConfigPath: "",
		UserConfigPath:        "",
		DeviceModelConfigPath: "",
		DeviceModelDB:         DeviceModelDB,
		Dir:                   dir,
		CSMSRootFile:          CSMSRootFile,
		CertificateDir:        CertificateDir,
		DC:                    dcOf(prof),
	}

	// EVerest numbers EVSEs from 1.
	for index := range data.EVSEList {
		data.EVSEList[index] = index + firstEVSE
	}

	if prof.OCPPVersion == profile.OCPP16 {
		data.Mode = modeOnly16
		data.ChargePointConfigPath = ocpp16BaseConfig
		data.UserConfigPath = path.Join(dir, OCPP16File)
	} else {
		data.DeviceModelConfigPath = path.Join(dir, ComponentConfigDir)
	}

	tmpl, err := template.New(ManagerFile).
		Funcs(template.FuncMap{"link": link}).Parse(managerTemplate)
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

// usesPassword reports whether the station signs in with a password. With the
// other security profiles nothing checks the password of the profile, and
// libocpp refuses a short one.
func usesPassword(prof profile.Profile) bool {
	return prof.SecurityProfile == profile.SecurityProfileBasic ||
		prof.SecurityProfile == profile.SecurityProfileTLS
}

// trustsSystem reports whether the station trusts the public authorities of its
// system for the CSMS: without a root of its own.
func trustsSystem(prof profile.Profile) bool {
	return prof.CSMSRootCA == ""
}

// uriOCPP16 returns the CSMS URL without its scheme. libocpp then adds ws or
// wss, as the security profile says, also after the CSMS has raised it with
// ChangeConfiguration (OCPP 1.6 Security Whitepaper, use case A05). With a
// scheme that does not fit, it goes back to the old profile.
func uriOCPP16(prof profile.Profile) string {
	_, address, _ := strings.Cut(baseURL(prof), "://")

	return address
}

// The settings of libocpp with the limit of an EVSE that has no charging
// profile. Without them it is 48 A on three phases.
const (
	keyLimitAmps  = "CompositeScheduleDefaultLimitAmps"
	keyLimitWatts = "CompositeScheduleDefaultLimitWatts"
	keyPhases     = "CompositeScheduleDefaultNumberPhases"
)

// limitAmps returns the current of an EVSE in whole ampere, rounded up. The
// fuse of the EVSE has the exact limit. A limit of the CSMS counts for what a
// DC charger gives, not for what it takes from the grid.
func limitAmps(prof profile.Profile) int {
	if prof.IsDC() {
		return int(math.Ceil(dcGridA(prof) * efficiency))
	}

	return int(math.Ceil(boardLimit(prof)))
}

func limitWatts(prof profile.Profile) int {
	if prof.IsDC() {
		return int(math.Ceil(prof.DCPowerW))
	}

	return int(math.Ceil(boardLimit(prof) * profile.NominalVoltage *
		float64(prof.PhaseCount())))
}

// renderOCPP16 returns the libocpp 1.6 user configuration: the keys that
// differ from the base configuration, with the profile's values. OCPPmulti
// merges it over the base as a JSON merge patch (RFC 7396).
func renderOCPP16(prof profile.Profile) ([]byte, error) {
	security := map[string]any{
		"SecurityProfile": prof.SecurityProfile,
	}
	if usesPassword(prof) {
		security["AuthorizationKey"] = prof.BasicAuthPassword
	}

	if prof.OrganizationName != "" {
		security["CpoName"] = prof.OrganizationName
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

	internal := map[string]any{
		"UseSslDefaultVerifyPaths": trustsSystem(prof),

		"ChargePointId":         prof.StationID,
		"CentralSystemURI":      uriOCPP16(prof),
		"ChargeBoxSerialNumber": prof.SerialNumber(),
		"ChargePointModel":      prof.Model,
		"ChargePointVendor":     prof.Vendor,
		"FirmwareVersion":       prof.FirmwareVersion,
		// The base config.json logs no message; "log" writes them as
		// text to [OCPPLogDir].
		"LogMessagesFormat": []string{"log"},
		keyLimitAmps:        limitAmps(prof),
		keyLimitWatts:       limitWatts(prof),
		keyPhases:           prof.PhaseCount(),
	}
	if prof.CountryName != "" {
		internal["SeccLeafSubjectCountry"] = prof.CountryName
	}

	config := map[string]any{
		"SmartCharging": map[string]any{
			"ChargingScheduleAllowedChargingRateUnit": rateUnits(prof),
		},
		"Internal": internal,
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

const wrapRender = "render: %w"

// deviceModel is the content of [DeviceModelFile].
type deviceModel struct {
	// Variables are the values to set, by component and variable name.
	Variables map[string]map[string]any `json:"variables"`
	// EVSEs is the number of EVSEs, each with one connector.
	EVSEs int `json:"evses"`
}

// connectionProfiles returns the only network connection profile, as the text
// that the variable holds.
func connectionProfiles(prof profile.Profile) (string, error) {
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

	connections, err := json.Marshal([]any{connection})
	if err != nil {
		return "", fmt.Errorf(wrapRender, err)
	}

	return string(connections), nil
}

// renderDeviceModel returns the device model of the station.
func renderDeviceModel(prof profile.Profile) ([]byte, error) {
	connections, err := connectionProfiles(prof)
	if err != nil {
		return nil, err
	}

	security := map[string]any{
		"Identity":        prof.StationID,
		"SecurityProfile": prof.SecurityProfile,
	}
	if usesPassword(prof) {
		security["BasicAuthPassword"] = prof.BasicAuthPassword
	}

	model := deviceModel{
		EVSEs: prof.EVSEs,
		Variables: map[string]map[string]any{
			// The phases of the EVSEs and the connectors come from the
			// simulated power board (docs/upstream.md).
			"ChargingStation": {"SupplyPhases": prof.PhaseCount()},
			"Connector":       {"ConnectorType": prof.ConnectorType},
			// EVerest cannot reset one EVSE. Without this it accepts the
			// Reset and does nothing, but it must reject it (B11.FR.09 of
			// OCPP 2.0.1 and 2.1 Part 2).
			"EVSE": {"AllowReset": false},
			"InternalCtrlr": {
				"AllowSecurityLevelZeroConnections": prof.SecurityProfile ==
					profile.SecurityProfileNone,
				"ChargeBoxSerialNumber":     prof.SerialNumber(),
				"ChargePointModel":          prof.Model,
				"ChargePointVendor":         prof.Vendor,
				"FirmwareVersion":           prof.FirmwareVersion,
				"LogMessagesFormat":         "log",
				"NetworkConnectionProfiles": connections,
				// Without it a station that loses its power never reports
				// the end of its transaction (docs/upstream.md).
				"ResumeTransactionsOnBoot": true,

				"SupportedOcppVersions":    subprotocol(prof.OCPPVersion),
				"UseSslDefaultVerifyPaths": trustsSystem(prof),
			},
			"SampledDataCtrlr": {
				"TxUpdatedInterval": int(prof.MeterInterval.Seconds()),
			},
			"SecurityCtrlr": security,
			"SmartChargingCtrlr": {
				keyLimitAmps:  limitAmps(prof),
				keyLimitWatts: limitWatts(prof),
				keyPhases:     prof.PhaseCount(),
			},
		},
	}

	if prof.OrganizationName != "" {
		security["OrganizationName"] = prof.OrganizationName
		// libocpp takes the country from here, also for the certificate of
		// the connection to the CSMS.
		model.Variables["ISO15118Ctrlr"] = map[string]any{
			"CountryName": prof.CountryName,
		}
	}

	return marshal(model)
}

func marshal(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, fmt.Errorf(wrapRender, err)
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
