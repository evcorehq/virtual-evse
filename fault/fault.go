// SPDX-License-Identifier: MIT

package fault

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/evcorehq/virtual-evse/mqtt"
)

// ErrUnknown is the error that [Fault.Validate] wraps.
var ErrUnknown = errors.New("unknown fault")

// Fault is something that is wrong with the hardware of an EVSE.
type Fault string

// The faults.
const (
	EmergencyStop    Fault = "emergency-stop"
	LockStuck        Fault = "lock-stuck"
	LockForced       Fault = "lock-forced"
	BrokenLatch      Fault = "broken-latch"
	CutCable         Fault = "cut-cable"
	PartialInsertion Fault = "partial-insertion"
	GroundFailure    Fault = "ground-failure"
	OverCurrent      Fault = "over-current"
	OverVoltage      Fault = "over-voltage"
	UnderVoltage     Fault = "under-voltage"
	ConnectorVoltage Fault = "connector-voltage"
	PowerLoss        Fault = "power-loss"
	BrownOut         Fault = "brown-out"
	HighTemperature  Fault = "high-temperature"
	CableWarm        Fault = "cable-warm"
	CableHot         Fault = "cable-hot"
	Contactor        Fault = "contactor"
	Pilot            Fault = "pilot"
	Proximity        Fault = "proximity"
	VehicleMode      Fault = "vehicle-mode"
	PowerMeter       Fault = "power-meter"
	EnergyManagement Fault = "energy-management"
	Tilt             Fault = "tilt"
	Water            Fault = "water"
	EnclosureOpen    Fault = "enclosure-open"
	Permanent        Fault = "permanent"
)

// The module of EVerest that has the hardware of an EVSE, and the prefix of the
// faults of its connector lock.
const (
	none        = 0
	boardModule = "yeti_driver_"
	lockPart    = "connector_lock"
	lockPrefix  = lockPart + "/"
)

// entry says what a fault is.
type entry struct {
	fault Fault
	// everest is its name for the simulated board, or its error type for the
	// connector lock.
	everest string
	about   string
	// goesOn tells that the station goes on with it.
	goesOn bool
}

func entries() []entry {
	return slices.Concat(outside(), inside())
}

// outside are the faults that a person or the place can cause.
func outside() []entry {
	return []entry{
		{
			EmergencyStop, "MREC8EmergencyStop",
			"somebody presses the emergency stop", false,
		},
		{
			LockStuck, lockPrefix + "MREC1ConnectorLockFailure",
			"the cable stays locked", false,
		},
		{
			LockForced, lockPrefix + "ConnectorLockUnexpectedOpen",
			"somebody pulls the cable out of its lock", false,
		},
		{
			BrokenLatch, "MREC25BrokenLatch",
			"the latch of the connector is broken", false,
		},
		{CutCable, "MREC26CutCable", "somebody cuts the cable", false},
		{
			PartialInsertion, "MREC20PartialInsertion",
			"the connector is not all the way in", false,
		},
		{Tilt, "TiltDetected", "the station leans, as after a crash", false},
		{Water, "WaterIngressDetected", "water is in the station", false},
		{EnclosureOpen, "EnclosureOpen", "the enclosure is open", false},
	}
}

// inside are those of the electric parts.
func inside() []entry {
	return []entry{
		{
			GroundFailure, "MREC2GroundFailure",
			"current leaks to earth in the station", false,
		},
		{
			OverCurrent, "MREC4OverCurrentFailure",
			"the current is too high", false,
		},
		{OverVoltage, "MREC5OverVoltage", "the voltage is too high", false},
		{UnderVoltage, "MREC6UnderVoltage", "the voltage is too low", false},
		{
			ConnectorVoltage, "MREC24ConnectorVoltageHigh",
			"the connector has a voltage when it should not", false,
		},
		{PowerLoss, "MREC15PowerLoss", "the grid is gone", false},
		{BrownOut, "BrownOut", "the supply of the board is too low", false},
		{
			HighTemperature, "MREC3HighTemperature",
			"the station is hot, and goes on", true,
		},
		{
			CableWarm, "MREC18CableOverTempDerate",
			"the cable is warm, and the station goes on", true,
		},
		{
			CableHot, "MREC19CableOverTempStop",
			"the cable is too hot to go on", false,
		},
		{
			Contactor, "MREC17EVSEContactorFault",
			"the contactor does not switch", false,
		},
		{Pilot, "MREC14PilotFault", "the control pilot is wrong", false},
		{
			Proximity, "MREC23ProximityFault",
			"the proximity pilot is wrong", false,
		},
		{
			VehicleMode, "MREC10InvalidVehicleMode",
			"the car is in a mode that cannot charge", false,
		},
		{
			PowerMeter, "powermeter/CommunicationFault",
			"the power meter does not answer", false,
		},
		{
			EnergyManagement, "EnergyManagement",
			"the energy management fails", false,
		},
		{Permanent, "PermanentFault", "the board has failed for good", false},
	}
}

// All returns every fault, those that a driver can cause first.
func All() []Fault {
	all := make([]Fault, none, len(entries()))
	for _, one := range entries() {
		all = append(all, one.fault)
	}

	return all
}

// Validate returns an error that wraps [ErrUnknown], or nil.
func (f Fault) Validate() error {
	if _, isKnown := f.entry(); !isKnown {
		return fmt.Errorf("%w %q", ErrUnknown, string(f))
	}

	return nil
}

// About says what happens to the station, in a few words.
func (f Fault) About() string {
	found, _ := f.entry()

	return found.about
}

// StopsCharging tells whether the station stops the charge while it has the
// fault. After [HighTemperature] and [CableWarm] it only reports it.
func (f Fault) StopsCharging() bool {
	found, isKnown := f.entry()

	return isKnown && !found.goesOn
}

func (f Fault) entry() (entry, bool) {
	known := entries()

	place := slices.IndexFunc(known, func(one entry) bool {
		return one.fault == f
	})
	if place < none {
		return entry{fault: f, everest: "", about: "", goesOn: false}, false
	}

	return known[place], true
}

// Command is one message to EVerest.
type Command struct {
	// Topic is the MQTT topic.
	Topic string
	// Payload is the message text.
	Payload []byte
}

// Raise returns the message that gives an EVSE the fault. now is its time.
func Raise(evse int, fault Fault, now time.Time) (Command, error) {
	return command(evse, fault, now, true)
}

// Clear returns the message that ends the fault.
func Clear(evse int, fault Fault, now time.Time) (Command, error) {
	return command(evse, fault, now, false)
}

func command(
	evse int, fault Fault, now time.Time, raises bool,
) (Command, error) {
	err := fault.Validate()
	if err != nil {
		return Command{}, err
	}

	found, _ := fault.entry()

	topic, message := mqtt.BoardErrorTopic(evse), any(boardError{
		Raise: strconv.FormatBool(raises), Type: found.everest,
	})
	if strings.HasPrefix(found.everest, lockPrefix) {
		module := boardModule + strconv.Itoa(evse)
		topic = mqtt.ModuleErrorTopic(module, lockPart, found.everest)
		message = lockError(evse, found, now, raises)
	}

	payload, err := json.Marshal(message)
	if err != nil {
		return Command{}, fmt.Errorf("fault: %w", err)
	}

	return Command{Topic: topic, Payload: payload}, nil
}

// boardError is what the simulated board reads (YetiSimulator,
// util/errors.cpp). Raise is a text there.
//
//nolint:tagliatelle // the names in EVerest
type boardError struct {
	Raise string `json:"raise"`
	Type  string `json:"error_type"`
}

// moduleError is an error between the modules of EVerest
// (lib/everest/framework, utils/error/error_json.cpp).
//
//nolint:tagliatelle // the names in EVerest
type moduleError struct {
	Data errorData `json:"data"`
	Kind string    `json:"msg_type"`
}

//nolint:tagliatelle // the names in EVerest
type errorData struct {
	Description string      `json:"description"`
	Message     string      `json:"message"`
	Origin      errorOrigin `json:"origin"`
	Severity    string      `json:"severity"`
	State       string      `json:"state"`
	SubType     string      `json:"sub_type"`
	Timestamp   string      `json:"timestamp"`
	Type        string      `json:"type"`
	UUID        string      `json:"uuid"`
	VendorID    string      `json:"vendor_id"`
}

//nolint:tagliatelle // the names in EVerest
type errorOrigin struct {
	Implementation string         `json:"implementation_id"`
	Mapping        map[string]int `json:"mapping"`
	Module         string         `json:"module_id"`
}

//nolint:revive // command says what raises means
func lockError(evse int, found entry, now time.Time, raises bool) moduleError {
	kind, state := "ClearError", "ClearedByModule"
	if raises {
		kind, state = "RaiseError", "Active"
	}

	module := boardModule + strconv.Itoa(evse)

	return moduleError{Kind: kind, Data: errorData{
		Description: found.about, Message: "Simulated fault event",
		Origin: errorOrigin{
			Implementation: lockPart, Mapping: map[string]int{"evse": evse},
			Module: module,
		},
		Severity: "High", State: state, SubType: "",
		Timestamp: now.UTC().Format("2006-01-02T15:04:05.000Z"),
		Type:      found.everest, UUID: idOf(module + found.everest),
		VendorID: "everest",
	}}
}

// idOf returns the same UUID for the same name, so that the end of a fault has
// the id of its start (version 8 of RFC 9562, section 5.8).
func idOf(name string) string {
	const (
		size                       = 16
		versionAt, variantAt       = 6, 8
		versionMask, version       = 0x0f, 0x80
		variantMask, variant       = 0x3f, 0x80
		part1, part2, part3, part4 = 4, 6, 8, 10
	)

	sum := sha256.Sum256([]byte(name))
	sum[versionAt] = sum[versionAt]&versionMask | version
	sum[variantAt] = sum[variantAt]&variantMask | variant

	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[:part1], sum[part1:part2],
		sum[part2:part3], sum[part3:part4], sum[part4:size])
}
