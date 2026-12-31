// SPDX-License-Identifier: MIT

package station

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/evcorehq/virtual-evse/fault"
)

// FaultAt is a fault that an EVSE has.
type FaultAt struct {
	EVSE  int
	Fault fault.Fault
}

// RaiseFault gives the hardware of the EVSE a fault. EVerest reports it to the
// CSMS, and most faults interrupt the charge. The fault lasts until
// [Station.ClearFault], or until the station boots again. One that the EVSE has
// already changes nothing.
func (s *Station) RaiseFault(evse int, kind fault.Fault) error {
	err := kind.Validate() // an empty name too
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	return s.setFault(evse, kind, func() error {
		found := FaultAt{EVSE: evse, Fault: kind}
		if slices.Contains(s.faults, found) {
			return nil
		}

		cmd, err := fault.Raise(evse, kind, time.Now())
		if err != nil {
			return fmt.Errorf(wrapStation, err)
		}

		err = s.command(cmd.Topic, cmd.Payload)
		if err == nil {
			s.faults = append(s.faults, found)
		}

		return err
	})
}

// ClearFault ends a fault of the EVSE, or every one when kind is empty. One
// that it does not have changes nothing.
func (s *Station) ClearFault(evse int, kind fault.Fault) error {
	return s.setFault(evse, kind, func() error {
		meant := slices.DeleteFunc(slices.Clone(s.faults),
			func(one FaultAt) bool {
				return one.EVSE != evse || kind != "" && one.Fault != kind
			})

		return s.endFaults(meant)
	})
}

// endFaults ends faults that the station has. The caller holds mu.
func (s *Station) endFaults(faults []FaultAt) error {
	for _, one := range faults {
		err := s.endFault(one)
		if err != nil {
			return err
		}
	}

	return nil
}

// endFault ends a fault that the station has. The caller holds mu.
func (s *Station) endFault(found FaultAt) error {
	cmd, err := fault.Clear(found.EVSE, found.Fault, time.Now())
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	err = s.command(cmd.Topic, cmd.Payload)
	if err != nil {
		return err
	}

	s.faults = slices.DeleteFunc(s.faults, func(one FaultAt) bool {
		return one == found
	})

	return nil
}

// Faults returns the faults that the station has now, by EVSE and name.
func (s *Station) Faults() ([]FaultAt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.bus == nil {
		return nil, ErrNotRunning
	}

	return slices.SortedFunc(slices.Values(s.faults),
		func(one, other FaultAt) int {
			return cmp.Or(cmp.Compare(one.EVSE, other.EVSE),
				cmp.Compare(one.Fault, other.Fault))
		}), nil
}

// setFault runs change while the station runs, and holds mu. An empty kind
// means every one.
func (s *Station) setFault(
	evse int, kind fault.Fault, change func() error,
) error {
	err := s.checkEVSE(evse)
	if err != nil {
		return err
	}

	if kind != "" {
		err = kind.Validate()
		if err != nil {
			return fmt.Errorf(wrapStation, err)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.bus == nil {
		return ErrNotRunning
	}

	return change()
}
