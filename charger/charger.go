// SPDX-License-Identifier: MIT

package charger

import (
	"errors"
	"fmt"
	"slices"

	"github.com/evcorehq/virtual-evse/profile"
)

// ErrUnknown is the error that [Find] wraps.
var ErrUnknown = errors.New("unknown charger")

// The EVerest connector types of the chargers. A c stands for a cable at the
// charger, an s for a socket.
const (
	cableType1  = "cType1"
	cableType2  = "cType2"
	socketType2 = "sType2"
	cableCCS2   = "cCCS2"
)

// absent is the place of what is not in a list.
const absent = -1

// The numbers of sockets or cables.
const (
	one  = 1
	two  = 2
	four = 4
)

// The currents of the chargers, in ampere.
const (
	ampere16 = 16
	ampere32 = 32
	ampere48 = 48
	ampere63 = 63

	ampere125 = 125
	ampere250 = 250
	ampere500 = 500
)

// The power and the voltage of the DC chargers.
const (
	noPower  = 0
	watt50k  = 50_000
	watt100k = 100_000
	watt150k = 150_000
	watt350k = 350_000

	volt500  = 500
	volt1000 = 1000
)

// Type is a type of charger. The name is also the model that the station
// reports to the CSMS.
type Type struct {
	// Name is the name to choose it by, such as "home-7kw".
	Name string
	// About says where such a charger stands, in a few words.
	About string
	// EVSEs is the number of cars that can charge at the same time.
	EVSEs int
	// ConnectorType is the EVerest connector type.
	ConnectorType string
	// MaxCurrentA is the maximum current per phase of each EVSE, in ampere.
	MaxCurrentA float64
	// Phases is 1 or 3.
	Phases int
	// DCPowerW and DCVoltageV are the maximum power of each EVSE of a DC
	// charger, in watt, and its maximum voltage. An AC charger has none.
	DCPowerW   float64
	DCVoltageV float64
}

// All returns every type, from the home to the depot.
func All() []Type {
	return slices.Concat(home(), work(), direct())
}

// home returns the types for a home and the street in front of it.
func home() []Type {
	return []Type{
		{
			Name: "home-7kw", About: "Wall box at home, one phase",
			EVSEs: one, ConnectorType: cableType2,
			MaxCurrentA: ampere32, Phases: profile.SinglePhase,
			DCPowerW: noPower, DCVoltageV: noPower,
		},
		{
			Name: "home-11kw", About: "Wall box at home, three phases",
			EVSEs: one, ConnectorType: cableType2,
			MaxCurrentA: ampere16, Phases: profile.ThreePhases,
			DCPowerW: noPower, DCVoltageV: noPower,
		},
		{
			Name:  "home-type1-11kw",
			About: "Wall box at home, Type 1 (SAE J1772) cable",
			EVSEs: one, ConnectorType: cableType1,
			MaxCurrentA: ampere48, Phases: profile.SinglePhase,
			DCPowerW: noPower, DCVoltageV: noPower,
		},
		{
			Name: "street-4kw", About: "Lamp post with a socket",
			EVSEs: one, ConnectorType: socketType2,
			MaxCurrentA: ampere16, Phases: profile.SinglePhase,
			DCPowerW: noPower, DCVoltageV: noPower,
		},
	}
}

// work returns the AC types for a workplace, the public and a depot.
func work() []Type {
	return []Type{
		{
			Name: "work-11kw", About: "Workplace post with two sockets",
			EVSEs: two, ConnectorType: socketType2,
			MaxCurrentA: ampere16, Phases: profile.ThreePhases,
			DCPowerW: noPower, DCVoltageV: noPower,
		},
		{
			Name: "public-22kw", About: "Public post with two sockets",
			EVSEs: two, ConnectorType: socketType2,
			MaxCurrentA: ampere32, Phases: profile.ThreePhases,
			DCPowerW: noPower, DCVoltageV: noPower,
		},
		{
			Name: "depot-22kw", About: "Depot of a vehicle fleet, four cables",
			EVSEs: four, ConnectorType: cableType2,
			MaxCurrentA: ampere32, Phases: profile.ThreePhases,
			DCPowerW: noPower, DCVoltageV: noPower,
		},
		{
			Name: "fast-43kw", About: "Fast AC charger with a cable",
			EVSEs: one, ConnectorType: cableType2,
			MaxCurrentA: ampere63, Phases: profile.ThreePhases,
			DCPowerW: noPower, DCVoltageV: noPower,
		},
	}
}

// direct returns the DC types.
func direct() []Type {
	return []Type{
		{
			Name: "fast-50kw", About: "Fast DC charger with one cable",
			EVSEs: one, ConnectorType: cableCCS2,
			MaxCurrentA: ampere125, Phases: profile.ThreePhases,
			DCPowerW: watt50k, DCVoltageV: volt500,
		},
		{
			Name: "fast-150kw", About: "Fast DC charger at a road, two cables",
			EVSEs: two, ConnectorType: cableCCS2,
			MaxCurrentA: ampere500, Phases: profile.ThreePhases,
			DCPowerW: watt150k, DCVoltageV: volt1000,
		},
		{
			Name:  "ultra-350kw",
			About: "Ultra-fast DC charger at a motorway, two cables",
			EVSEs: two, ConnectorType: cableCCS2,
			MaxCurrentA: ampere500, Phases: profile.ThreePhases,
			DCPowerW: watt350k, DCVoltageV: volt1000,
		},
		{
			Name:  "depot-dc-100kw",
			About: "DC charger in a depot of vans or buses, two cables",
			EVSEs: two, ConnectorType: cableCCS2,
			MaxCurrentA: ampere250, Phases: profile.ThreePhases,
			DCPowerW: watt100k, DCVoltageV: volt1000,
		},
	}
}

// Find returns the type of a name. An unknown name gives [ErrUnknown].
func Find(name string) (Type, error) {
	all := All()

	place := slices.IndexFunc(all, func(one Type) bool {
		return one.Name == name
	})
	if place == absent {
		return Type{}, fmt.Errorf("%w: %q", ErrUnknown, name)
	}

	return all[place], nil
}

// PowerW returns the maximum power of each EVSE, in watt.
func (t Type) PowerW() float64 {
	if t.IsDC() {
		return t.DCPowerW
	}

	return t.MaxCurrentA * profile.NominalVoltage * float64(t.Phases)
}

// IsDC says that the type charges with direct current.
func (t Type) IsDC() bool {
	return t.DCPowerW > noPower
}
