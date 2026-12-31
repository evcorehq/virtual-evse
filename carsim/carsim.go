// SPDX-License-Identifier: MIT

package carsim

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/evcorehq/virtual-evse/mqtt"
)

// ErrInvalidDemand is the error that [Demand.Validate] wraps.
var ErrInvalidDemand = errors.New("invalid car demand")

// Phase counts the car can draw on. EvManager treats any value other than
// "3" as one phase.
const (
	SinglePhase = 1
	ThreePhases = 3
)

// park is how long, in seconds, a list waits at its end. EvManager stops
// following the control pilot when a list ends, so every list that leaves
// the car plugged in ends with this sleep. 36000 seconds (10 hours) is the
// value EvManager's own documentation and code use.
const park = "sleep 36000"

// noCurrent is zero ampere.
const noCurrent = 0.0

// shortestFloat and float64Bits make strconv.FormatFloat print the
// shortest text that reads back as the same float64.
const (
	shortestFloat = -1
	float64Bits   = 64
)

// Car command names of EvManager (car_simulatorImpl.cpp, everest-core
// 2026.10.0).
const (
	cmdWaitPowerReady     = "iec_wait_pwr_ready"
	cmdDrawPowerRegulated = "draw_power_regulated"
	cmdPause              = "pause"
	cmdUnplug             = "unplug"
	cmdFault              = "rcd_current 30"

	cmdDCStart  = "iso_start_v2g_session dc"
	cmdDCMatch  = "sleep 1;iso_wait_slac_matched"
	cmdDCCharge = "iso_wait_pwr_ready;iso_dc_power_on;" +
		"iso_wait_for_stop 36000"
	cmdDCStop   = "iso_stop_charging;iso_wait_v2g_session_stopped"
	cmdDCPause  = "iso_pause_charging;iso_wait_for_resume"
	cmdDCWakeUp = "iso_start_bcb_toggle 3;iso_wait_pwm_is_running"
	separator   = ";"
)

// Command is one message to the simulated car.
type Command struct {
	// Topic is the MQTT topic.
	Topic string
	// Payload is the message text.
	Payload string
}

// Demand is the power the car asks for in basic AC charging (IEC 61851).
type Demand struct {
	// CurrentA is the current per phase, in ampere. It must be above 0.
	CurrentA float64
	// Phases is [SinglePhase] or [ThreePhases].
	Phases int
}

// Validate checks the demand. It returns an error that wraps
// [ErrInvalidDemand], or nil.
func (d Demand) Validate() error {
	// The first comparison also refuses NaN.
	if !(d.CurrentA > noCurrent) || d.CurrentA > math.MaxFloat64 {
		return fmt.Errorf("%w: CurrentA %v is not a current above 0",
			ErrInvalidDemand, d.CurrentA)
	}

	if d.Phases != SinglePhase && d.Phases != ThreePhases {
		return fmt.Errorf("%w: Phases %d is not 1 or 3",
			ErrInvalidDemand, d.Phases)
	}

	return nil
}

func (d Demand) draw() string {
	return cmdDrawPowerRegulated + " " +
		strconv.FormatFloat(d.CurrentA, 'g', shortestFloat, float64Bits) + "," +
		strconv.Itoa(d.Phases)
}

func list(commands ...string) string {
	return strings.Join(commands, separator)
}

// PlugIn connects the car to the connector. The car waits until the EVSE
// offers power, which it does once the session is authorized, then draws
// the demand until the next command.
func PlugIn(connectorID int, demand Demand) (Command, error) {
	err := demand.Validate()
	if err != nil {
		return Command{}, err
	}

	return Command{
		Topic:   mqtt.CarTopic(connectorID, mqtt.CarExecuteChargingSession),
		Payload: list(cmdWaitPowerReady, demand.draw(), park),
	}, nil
}

// SetDemand changes the power the plugged-in car draws. It also resumes a
// paused car.
func SetDemand(connectorID int, demand Demand) (Command, error) {
	err := demand.Validate()
	if err != nil {
		return Command{}, err
	}

	return Command{
		Topic:   mqtt.CarTopic(connectorID, mqtt.CarModifyChargingSession),
		Payload: list(demand.draw(), park),
	}, nil
}

// Pause stops the car drawing power while it stays plugged in (control
// pilot back to state B).
func Pause(connectorID int) Command {
	return modify(connectorID, cmdPause, park)
}

// Fault makes the car leak 30 mA to earth while it stays plugged in. The
// residual current device of the station reports an error above 5 mA, until
// the car is unplugged. The car command error_e (control pilot state E) is
// no use here: the simulated station then stays in that state for good
// (docs/upstream.md).
func Fault(connectorID int) Command {
	return modify(connectorID, cmdFault, park)
}

// Unplug disconnects the car.
func Unplug(connectorID int) Command {
	return modify(connectorID, cmdUnplug)
}

// PlugInDC connects the car to a connector of a DC charger. The car talks to
// the charger (ISO 15118-2), and charges once the session is authorized. It
// asks for the power that EvManager has in its configuration.
func PlugInDC(connectorID int) Command {
	return Command{
		Topic:   mqtt.CarTopic(connectorID, mqtt.CarExecuteChargingSession),
		Payload: list(cmdDCMatch, cmdDCStart, cmdDCCharge, park),
	}
}

// PauseDC is [Pause] for a car at a DC charger.
func PauseDC(connectorID int) Command {
	return modify(connectorID, cmdDCPause)
}

// ResumeDC makes a car that [PauseDC] paused charge again.
func ResumeDC(connectorID int) Command {
	return modify(connectorID, cmdDCWakeUp, cmdDCStart, cmdDCCharge, park)
}

// UnplugDC ends the charge of a car at a DC charger, and disconnects it.
func UnplugDC(connectorID int) Command {
	return modify(connectorID, cmdDCStop, cmdUnplug)
}

func modify(connectorID int, commands ...string) Command {
	return Command{
		Topic:   mqtt.CarTopic(connectorID, mqtt.CarModifyChargingSession),
		Payload: list(commands...),
	}
}
