// SPDX-License-Identifier: MIT

package profile

import (
	"errors"
	"fmt"
	"math"
	"net/url"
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

// minEVSEs is the smallest number of EVSEs a station has.
const minEVSEs = 1

// The most characters of the fields of BootNotification. OCPP 1.6 section
// 6.7: chargePointVendor and chargePointModel are a CiString20Type,
// firmwareVersion is a CiString50Type. OCPP 2.0.1 and 2.1 Part 2 allow a
// vendorName of 50; the stricter limit applies to every version.
const (
	maxVendorLength   = 20
	maxModelLength    = 20
	maxFirmwareLength = 50
)

// minCurrentA is the smallest current that EVerest gets: the render package
// writes one decimal.
const minCurrentA = 0.1

// noInterval sends no periodic meter values.
const noInterval = 0

// Field names and reasons in validation errors.
const (
	fieldStationID     = "StationID"
	fieldCSMSURL       = "CSMSURL"
	fieldPassword      = "BasicAuthPassword"
	fieldMeterInterval = "MeterInterval"
	fieldVendor        = "Vendor"
	fieldModel         = "Model"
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
	// 0 and 1, wss for 2 and 3. It has no query and no fragment, because the
	// identity comes after it.
	CSMSURL string
	// SecurityProfile is 0 (none) to 3.
	SecurityProfile int
	// BasicAuthPassword is the password for HTTP Basic authentication.
	// Security profiles 1 and 2 need it, with 16 to 40 characters.
	BasicAuthPassword string
	// EVSEs is the number of EVSEs, one connector each.
	EVSEs int
	// ConnectorType is the EVerest connector type of every connector, for
	// example "cType2". It has no quote, backslash or control character.
	ConnectorType string
	// MaxCurrentA is the maximum current per phase of each EVSE, in ampere.
	// It is at least 0.1.
	MaxCurrentA float64
	// Vendor, Model and FirmwareVersion are reported in BootNotification.
	// Vendor and Model have 1 to 20 bytes, FirmwareVersion at most 50. A
	// character outside ASCII takes more than one byte.
	Vendor          string
	Model           string
	FirmwareVersion string
	// MeterInterval is the time between two meter values during a
	// transaction, in whole seconds: MeterValueSampleInterval (OCPP 1.6
	// section 9.1.19), or SampledDataCtrlr.TxUpdatedInterval (OCPP 2.0.1 and
	// 2.1 Part 2, use case J02). Zero sends none.
	MeterInterval time.Duration
}

// Validate checks the profile. It returns an error that wraps
// [ErrInvalidProfile] and names the first wrong field, or nil.
func (p Profile) Validate() error {
	checks := []func() error{
		p.checkVersion,
		p.checkStationID,
		p.checkSecurityProfile,
		p.checkURL,
		p.checkPassword,
		p.checkEVSEs,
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
	if err != nil || parsed.Hostname() == "" {
		return invalid(fieldCSMSURL, "%q is not a URL", p.CSMSURL)
	}

	if strings.ContainsAny(p.CSMSURL, "?#") {
		return invalid(fieldCSMSURL, "%q has a query or a fragment",
			p.CSMSURL)
	}

	want := "ws"
	if p.SecurityProfile >= SecurityProfileTLS {
		want = "wss"
	}

	if parsed.Scheme != want {
		return invalid(fieldCSMSURL, "security profile %d needs %s, not %q",
			p.SecurityProfile, want, parsed.Scheme)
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
	case p.EVSEs < minEVSEs:
		return invalid("EVSEs", "%d is less than %d", p.EVSEs, minEVSEs)
	case p.ConnectorType == "":
		return invalid("ConnectorType", reasonEmpty)
	case strings.ContainsFunc(p.ConnectorType, breaksYAML):
		return invalid("ConnectorType",
			"%q has a quote, a backslash or a control character",
			p.ConnectorType)
	case !(p.MaxCurrentA >= minCurrentA) ||
		p.MaxCurrentA > math.MaxFloat64:
		return invalid("MaxCurrentA", "%g is not a current of %g or more",
			p.MaxCurrentA, minCurrentA)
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
	switch {
	case p.Vendor == "":
		return invalid(fieldVendor, reasonEmpty)
	case p.Model == "":
		return invalid(fieldModel, reasonEmpty)
	default:
	}

	return errors.Join(
		checkLength(fieldVendor, p.Vendor, maxVendorLength),
		checkLength(fieldModel, p.Model, maxModelLength),
		checkLength("FirmwareVersion", p.FirmwareVersion, maxFirmwareLength),
	)
}

// checkLength counts bytes. OCPP 1.6 allows only ASCII in a CiString, and a
// consumer that counts bytes refuses a longer text.
func checkLength(field, text string, longest int) error {
	if len(text) > longest {
		return invalid(field, "longer than %d bytes", longest)
	}

	return nil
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
