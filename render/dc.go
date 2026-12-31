// SPDX-License-Identifier: MIT

package render

import (
	"fmt"
	"math"
	"strconv"

	"github.com/evcorehq/virtual-evse/profile"
)

// The simulated car of a DC charger has a battery of 800 V where the charger
// goes that far, and of 400 V elsewhere.
const (
	carVoltage     = 400
	highCarVoltage = 800
)

const (
	// efficiency is what DCSupplySimulator says that it loses nothing of.
	efficiency = 0.9
	// leastSliceW is the default of the energy manager.
	leastSliceW = 500
	// shortest writes as many decimals as the number has.
	shortest = -1
)

// dcData is what a DC charger adds to the manager configuration. EVerest
// takes whole numbers for the car, and the exact current for the charger.
type dcData struct {
	PowerW      int
	VoltageV    int
	CurrentA    string
	CarLimitA   int
	CarVoltageV int
	CarCurrentA int
	SliceW      int
}

// dcOf returns nil for an AC charger.
func dcOf(prof profile.Profile) *dcData {
	if !prof.IsDC() {
		return nil
	}

	car := carVoltage
	if prof.DCVoltageV >= highCarVoltage {
		car = highCarVoltage
	}

	return &dcData{
		PowerW:   int(math.Ceil(prof.DCPowerW)),
		VoltageV: int(prof.DCVoltageV),
		CurrentA: exact(prof.MaxCurrentA),
		CarLimitA: int(math.Min(math.Ceil(prof.MaxCurrentA),
			math.MaxInt32)),
		CarVoltageV: car,
		CarCurrentA: int(math.Ceil(math.Min(prof.MaxCurrentA,
			prof.DCPowerW/float64(car)))),
		SliceW: int(math.Max(leastSliceW,
			math.Ceil(prof.DCPowerW/sliceCount))),
	}
}

// exact returns the number without an exponent.
func exact(number float64) string {
	return strconv.FormatFloat(number, 'f', shortest, ampereBits)
}

// dcGridA is the current per phase that an EVSE takes from the grid at its
// maximum power.
func dcGridA(prof profile.Profile) float64 {
	return prof.DCPowerW / efficiency / profile.NominalVoltage /
		profile.ThreePhases
}

// rateUnits returns the units of a charging profile that a station of OCPP
// 1.6 takes. The limit of a DC charger is a power.
func rateUnits(prof profile.Profile) string {
	if prof.IsDC() {
		return "Power,Current"
	}

	return "Current"
}

// Links returns the names of the network links that a station needs: one for
// each EVSE of a DC charger, on which it talks to its car, and none for AC.
func Links(prof profile.Profile) []string {
	if !prof.IsDC() {
		return nil
	}

	links := make([]string, prof.EVSEs)
	for index := range links {
		links[index] = link(index + firstEVSE)
	}

	return links
}

func link(evse int) string { return fmt.Sprintf("vevse-car%d", evse) }
