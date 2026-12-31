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
}

// All returns every type, from the home to the depot.
func All() []Type {
	return []Type{
		{
			Name: "home-7kw", About: "Wall box at home, one phase",
			EVSEs: one, ConnectorType: cableType2,
			MaxCurrentA: ampere32, Phases: profile.SinglePhase,
		},
		{
			Name: "home-11kw", About: "Wall box at home, three phases",
			EVSEs: one, ConnectorType: cableType2,
			MaxCurrentA: ampere16, Phases: profile.ThreePhases,
		},
		{
			Name:  "home-type1-11kw",
			About: "Wall box at home, Type 1 (SAE J1772) cable",
			EVSEs: one, ConnectorType: cableType1,
			MaxCurrentA: ampere48, Phases: profile.SinglePhase,
		},
		{
			Name: "street-4kw", About: "Lamp post with a socket",
			EVSEs: one, ConnectorType: socketType2,
			MaxCurrentA: ampere16, Phases: profile.SinglePhase,
		},
		{
			Name: "work-11kw", About: "Workplace post with two sockets",
			EVSEs: two, ConnectorType: socketType2,
			MaxCurrentA: ampere16, Phases: profile.ThreePhases,
		},
		{
			Name: "public-22kw", About: "Public post with two sockets",
			EVSEs: two, ConnectorType: socketType2,
			MaxCurrentA: ampere32, Phases: profile.ThreePhases,
		},
		{
			Name: "depot-22kw", About: "Depot of a vehicle fleet, four cables",
			EVSEs: four, ConnectorType: cableType2,
			MaxCurrentA: ampere32, Phases: profile.ThreePhases,
		},
		{
			Name: "fast-43kw", About: "Fast AC charger with a cable",
			EVSEs: one, ConnectorType: cableType2,
			MaxCurrentA: ampere63, Phases: profile.ThreePhases,
		},
	}
}

// Names returns the name of every type, in the order of [All].
func Names() []string {
	all := All()
	names := make([]string, len(all))

	for index, one := range all {
		names[index] = one.Name
	}

	return names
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
	return t.MaxCurrentA * profile.NominalVoltage * float64(t.Phases)
}
