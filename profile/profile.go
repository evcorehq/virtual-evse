// SPDX-License-Identifier: MIT

package profile

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Version is the OCPP version a station speaks.
type Version string

// The OCPP versions virtual-evse supports (ADR 0011).
const (
	OCPP16  Version = "1.6"
	OCPP201 Version = "2.0.1"
	OCPP21  Version = "2.1"
)

// Security profiles. Profile 0 means no security: plain ws, no credentials.
// Profiles 1 to 3 are those of the OCPP 1.6 Security Whitepaper and of
// OCPP 2.0.1 and 2.1 Part 2, section A00.
const (
	SecurityProfileNone  = 0
	SecurityProfileBasic = 1
	SecurityProfileTLS   = 2
	SecurityProfileMTLS  = 3
)

// maxStationIDLength is the longest station identity. OCPP 2.0.1 and 2.1
// Part 4, section 3.1.1, limit it to 48 characters; 1.6 has no limit, so
// the stricter one applies to every version.
const maxStationIDLength = 48

// maxSerialLength is the longest serial number in BootNotification: a
// CiString25Type (OCPP 1.6 section 6.3), a string[25] (OCPP 2.0.1 and 2.1
// Part 2, ChargingStationType).
const maxSerialLength = 25

// stationIDChars are the characters of an OCPP identifierString (OCPP
// 2.0.1 Part 2 and 2.1 Part 2, section 2.1.4) without ":", which OCPP-J
// section 3.1.1 forbids in the station identity. 1.6 sets no character
// set, so this one applies to every version.
const stationIDChars = "abcdefghijklmnopqrstuvwxyz" +
	"ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789*-_=+|@."

// Password length limits. OCPP 2.0.1 and 2.1 A00.FR.205: at least 16
// characters, at most the maxLimit of BasicAuthPassword, which is at
// least 40. OCPP 1.6 Security Whitepaper A00.FR.205: AuthorizationKey of
// at most 40 hexadecimal digits. 40 fits every version.
const (
	minPasswordLength = 16
	maxPasswordLength = 40
)

// The number of EVSEs of a station. OCPP has no upper limit. maxEVSEs is a
// limit of virtual-evse: EVerest starts several processes for each EVSE.
const (
	minEVSEs = 1
	maxEVSEs = 100
)

// The most characters of the fields of BootNotification. OCPP 1.6 section
// 6.3: chargePointVendor and chargePointModel are a CiString20Type,
// firmwareVersion is a CiString50Type. OCPP 2.0.1 and 2.1 Part 2 allow a
// vendorName of 50, but libocpp has the limit of 20 for them too. The
// firmware version is optional in every OCPP version. libocpp always sends
// it and refuses an empty one (docs/upstream.md).
const (
	maxVendorLength   = 20
	maxModelLength    = 20
	maxFirmwareLength = 50
)

// minCurrentA is the smallest current that EVerest gets: the render package
// writes one decimal.
const minCurrentA = 0.1

// The phases of an EVSE. A profile that does not say has three.
const (
	SinglePhase = 1
	ThreePhases = 3
	unsaid      = 0
)

// The voltage of a DC charger, in volt. The simulated car has a battery of
// 400 V, or of 800 V where the charger goes that far, and the highest voltage
// of a connector for cars is 1000 V (IEC 62196-3).
const (
	minDCVoltageV = 400
	maxDCVoltageV = 1000
	noPower       = 0
)

// NominalVoltage is the voltage between a phase and the neutral of the
// simulated grid, in volt (EVerest's YetiSimulator).
const NominalVoltage = 230

// The TCP ports.
const (
	minPort = 1
	maxPort = 65535
)

// plusInf is the sign of the infinity that a huge current gives for all EVSEs
// together.
const plusInf = 1

// noInterval sends no periodic meter values.
const noInterval = 0

// Field names and reasons in validation errors.
const (
	fieldStationID     = "StationID"
	fieldCSMSURL       = "CSMSURL"
	fieldPassword      = "BasicAuthPassword"
	fieldMeterInterval = "MeterInterval"
	fieldRootCA        = "CSMSRootCA"
	fieldCertificate   = "Certificate"
	fieldOrganization  = "OrganizationName"
	fieldCountry       = "CountryName"
	fieldVendor        = "Vendor"
	fieldModel         = "Model"
	fieldFirmware      = "FirmwareVersion"
	reasonEmpty        = "empty"
)

// ErrInvalidProfile is the error every validation failure wraps.
var ErrInvalidProfile = errors.New("invalid station profile")

// Profile is one virtual charging station.
type Profile struct {
	// OCPPVersion is the OCPP version the station speaks.
	OCPPVersion Version
	// StationID is the charging station identity. The station adds it as
	// the last segment of the connection URL (OCPP-J section 3.1.1). It has
	// 1 to 48 characters from a-z, A-Z, 0-9 and *-_=+|@.
	StationID string
	// CSMSURL is the base WebSocket URL of the CSMS, without the station
	// identity, for example "ws://localhost:8081/". ws for security profiles
	// 0 and 1, wss for 2 and 3, in lowercase. It has no query and no
	// fragment, because the identity comes after it, and no user and no
	// space.
	CSMSURL string
	// SecurityProfile is 0 (none) to 3.
	SecurityProfile int
	// BasicAuthPassword is the password for HTTP Basic authentication.
	// Security profiles 1 and 2 need it, with 16 to 40 characters. The
	// others do not use it.
	BasicAuthPassword string
	// EVSEs is the number of EVSEs, 1 to 100, with one connector each. The
	// upper limit is one of virtual-evse, not of OCPP.
	EVSEs int
	// ConnectorType is the EVerest connector type of every connector, for
	// example "cType2". It has no quote, backslash or control character.
	ConnectorType string
	// MaxCurrentA is the maximum current of each EVSE, in ampere: per phase
	// with AC, of the cable with DC. It is at least 0.1.
	MaxCurrentA float64
	// Phases is the number of phases of each EVSE: 1 or 3. Zero stands for
	// 3. A DC charger has three, on the side of the grid.
	Phases int
	// DCPowerW and DCVoltageV make a DC charger: the maximum power of each
	// EVSE in watt, and its maximum voltage, 400 to 1000 V. Both are zero for
	// an AC charger. The simulated car of a DC charger asks for all the power
	// (ISO 15118-2).
	DCPowerW   float64
	DCVoltageV float64
	// Vendor, Model and FirmwareVersion are reported in BootNotification.
	// Vendor and Model have 1 to 20 bytes, FirmwareVersion 1 to 50. With
	// OCPP 1.6 they have only printable ASCII characters. Any other one takes
	// more than one byte. EVerest is stricter than OCPP here: it needs a
	// firmware version, and OCPP 2.x allows a vendor of 50.
	Vendor          string
	Model           string
	FirmwareVersion string
	// MeterInterval is the time between two meter values during a
	// transaction, in whole seconds: MeterValueSampleInterval (OCPP 1.6
	// section 9.1.19), or SampledDataCtrlr.TxUpdatedInterval (OCPP 2.0.1 and
	// 2.1 Part 2, use case J02). Zero sends none.
	MeterInterval time.Duration
	// CSMSRootCA holds the root certificates that the station trusts for the
	// CSMS, as PEM, or nothing. With security profiles 2 and 3 a station
	// without one trusts the public authorities of its system. With one it
	// trusts no other, until the CSMS installs more. With profiles 0 and 1
	// it waits for the day when the CSMS raises the profile.
	CSMSRootCA string
	// Certificate and CertificateKey are the client certificate of the
	// station and its private key without a passphrase, as PEM. Security
	// profile 3 needs both. The others can have them, for a CSMS that raises
	// the profile. The certificate comes first, its intermediates follow.
	// The CSMS checks the names in it (OCPP 2.0.1 and 2.1 Part 2,
	// A00.FR.404 and A00.FR.405), so no rule here does.
	Certificate    string
	CertificateKey string
	// OrganizationName and CountryName go into the certificate requests of
	// the station: the operator that owns it, and its country as two capital
	// letters (ISO 3166-1), such as "ES". A CSMS that asks for a new
	// certificate (OCPP 1.6 Security Whitepaper, and OCPP 2.0.1 and 2.1
	// Part 2, use case A02) needs them there. OCPP wants only the
	// organization, but EVerest makes no request with OCPP 2.x without a
	// country. So both are set, or neither. The
	// organization has 1 to 64 characters, the limit of RFC 5280, and
	// only printable ASCII ones, because EVerest writes others wrong. The CSMS
	// can change them.
	OrganizationName string
	CountryName      string
}

// SerialNumber returns the serial number that the station reports in
// BootNotification: its identity, up to 25 characters. The certificate of a
// station has it as its commonName.
func (p Profile) SerialNumber() string {
	return p.StationID[:min(len(p.StationID), maxSerialLength)]
}

// PhaseCount returns the number of phases of each EVSE, 1 or 3.
func (p Profile) PhaseCount() int {
	if p.Phases == unsaid {
		return ThreePhases
	}

	return p.Phases
}

// IsDC reports whether the station charges with direct current.
func (p Profile) IsDC() bool { return p.DCPowerW > noPower }

// Validate checks the profile. It returns an error that wraps
// [ErrInvalidProfile] and names the first wrong field, or nil.
func (p Profile) Validate() error {
	checks := []func() error{
		p.checkVersion,
		p.checkStationID,
		p.checkSecurityProfile,
		p.checkURL,
		p.checkPassword,
		p.checkRootCA,
		p.checkCertificate,
		p.checkCertificateNames,
		p.checkEVSEs,
		p.checkPhases,
		p.checkDC,
		p.checkBootFields,
		p.checkMeterInterval,
	}

	for _, check := range checks {
		err := check()
		if err != nil {
			return err
		}
	}

	return nil
}

func invalid(field, format string, args ...any) error {
	return fmt.Errorf("%w: %s: %s",
		ErrInvalidProfile, field, fmt.Sprintf(format, args...))
}

func (p Profile) checkVersion() error {
	switch p.OCPPVersion {
	case OCPP16, OCPP201, OCPP21:
		return nil
	default:
		return invalid("OCPPVersion", "%q is not 1.6, 2.0.1 or 2.1",
			p.OCPPVersion)
	}
}

func (p Profile) checkStationID() error {
	switch {
	case p.StationID == "":
		return invalid(fieldStationID, reasonEmpty)
	case len(p.StationID) > maxStationIDLength:
		return invalid(fieldStationID, "longer than %d characters",
			maxStationIDLength)
	case strings.Trim(p.StationID, stationIDChars) != "":
		return invalid(fieldStationID,
			"%q has a character outside a-z, A-Z, 0-9 and *-_=+|@.",
			p.StationID)
	default:
		return nil
	}
}

func (p Profile) checkSecurityProfile() error {
	if p.SecurityProfile < SecurityProfileNone ||
		p.SecurityProfile > SecurityProfileMTLS {
		return invalid("SecurityProfile", "%d is not 0 to 3",
			p.SecurityProfile)
	}

	return nil
}

// checkURL checks that the CSMS URL is a URL whose scheme fits the security
// profile: ws for 0 and 1, wss for 2 and 3.
func (p Profile) checkURL() error {
	parsed, err := url.Parse(p.CSMSURL)
	if err != nil || parsed.Hostname() == "" { // it can have a password
		return invalid(fieldCSMSURL, "it is not a URL with a host")
	}

	err = checkParts(p.CSMSURL, parsed)
	if err != nil {
		return err
	}

	want := "ws"
	if p.SecurityProfile >= SecurityProfileTLS {
		want = "wss"
	}

	// EVerest reads the scheme as it is written, so WS is another one.
	if scheme, _, _ := strings.Cut(p.CSMSURL, ":"); scheme != want {
		return invalid(fieldCSMSURL, "security profile %d needs %s, not %q",
			p.SecurityProfile, want, scheme)
	}

	return nil
}

// checkParts refuses what a URL can have and EVerest cannot use. text is the
// URL before it was parsed.
func checkParts(text string, parsed *url.URL) error {
	switch {
	case parsed.User != nil: // the text can have a password
		return invalid(fieldCSMSURL, "it has a user")
	case strings.ContainsAny(text, "?#"):
		return invalid(fieldCSMSURL, "%q has a query or a fragment", text)
	case strings.ContainsFunc(text, unicode.IsSpace):
		return invalid(fieldCSMSURL, "%q has a space", text)
	case parsed.Port() == "":
		return nil
	default:
	}

	port, err := strconv.Atoi(parsed.Port())
	if err != nil || port < minPort || port > maxPort {
		return invalid(fieldCSMSURL, "the port %s is not %d to %d",
			parsed.Port(), minPort, maxPort)
	}

	return nil
}

// checkPassword checks that security profiles 1 and 2 have a password of
// 16 to 40 characters.
func (p Profile) checkPassword() error {
	needsPassword := p.SecurityProfile == SecurityProfileBasic ||
		p.SecurityProfile == SecurityProfileTLS
	if !needsPassword {
		return nil
	}

	length := utf8.RuneCountInString(p.BasicAuthPassword)
	if length < minPasswordLength || length > maxPasswordLength {
		return invalid(fieldPassword,
			"security profile %d needs %d to %d characters, not %d",
			p.SecurityProfile, minPasswordLength, maxPasswordLength, length)
	}

	return nil
}

func (p Profile) checkEVSEs() error {
	switch {
	case p.EVSEs < minEVSEs || p.EVSEs > maxEVSEs:
		return invalid("EVSEs", "%d is not %d to %d", p.EVSEs, minEVSEs,
			maxEVSEs)
	case p.ConnectorType == "":
		return invalid("ConnectorType", reasonEmpty)
	case strings.ContainsFunc(p.ConnectorType, breaksYAML):
		return invalid("ConnectorType",
			"%q has a quote, a backslash or a control character",
			p.ConnectorType)
	case !(p.MaxCurrentA >= minCurrentA) || // NaN is not either
		math.IsInf(p.MaxCurrentA*float64(p.EVSEs), plusInf):
		return invalid("MaxCurrentA", "%g is not a current of %g or more",
			p.MaxCurrentA, minCurrentA)
	default:
		return nil
	}
}

func (p Profile) checkPhases() error {
	switch p.PhaseCount() {
	case SinglePhase, ThreePhases:
		return nil
	default:
		return invalid("Phases", "%d is not 1 or 3", p.Phases)
	}
}

func (p Profile) checkDC() error {
	switch {
	case p.DCPowerW == noPower && p.DCVoltageV == noPower:
		return nil
	case !(p.DCPowerW > noPower && p.DCPowerW <= math.MaxInt32):
		return invalid("DCPowerW", "%g is not a power above 0, up to %d W",
			p.DCPowerW, math.MaxInt32)
	case !(p.DCVoltageV >= minDCVoltageV && p.DCVoltageV <= maxDCVoltageV):
		return invalid("DCVoltageV", "%g is not %d to %d", p.DCVoltageV,
			minDCVoltageV, maxDCVoltageV)
	case p.PhaseCount() != ThreePhases:
		return invalid("Phases", "a DC charger needs %d", ThreePhases)
	default:
		return nil
	}
}

// breaksYAML reports whether a character ends or changes the quoted text of
// the connector type in the EVerest manager configuration.
func breaksYAML(char rune) bool {
	return char == '"' || char == '\\' || unicode.IsControl(char)
}

func (p Profile) checkBootFields() error {
	return errors.Join(
		p.checkText(fieldVendor, p.Vendor, maxVendorLength),
		p.checkText(fieldModel, p.Model, maxModelLength),
		p.checkText(fieldFirmware, p.FirmwareVersion, maxFirmwareLength),
	)
}

// checkText checks a field of BootNotification. It counts bytes, because a
// consumer that counts them refuses a longer text. OCPP 1.6 allows only
// printable ASCII in a CiString.
func (p Profile) checkText(field, text string, longest int) error {
	switch {
	case text == "":
		return invalid(field, reasonEmpty)
	case len(text) > longest:
		return invalid(field, "longer than %d bytes", longest)
	case p.OCPPVersion == OCPP16 && strings.ContainsFunc(text, isNotASCII):
		return invalid(field, "%q has a character that OCPP 1.6 forbids",
			text)
	default:
		return nil
	}
}

// isNotASCII reports whether a character is not a printable one of ASCII.
func isNotASCII(char rune) bool {
	return char > unicode.MaxASCII || !unicode.IsPrint(char)
}

func (p Profile) checkMeterInterval() error {
	switch {
	case p.MeterInterval == noInterval:
		return nil
	case p.MeterInterval < noInterval ||
		p.MeterInterval%time.Second != noInterval:
		return invalid(fieldMeterInterval, "%s is not in whole seconds",
			p.MeterInterval)
	default:
		return nil
	}
}
