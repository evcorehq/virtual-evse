// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"strconv"

	"github.com/evcorehq/virtual-evse/charger"
	"github.com/evcorehq/virtual-evse/internal/tui"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
)

const (
	flagCharger = "charger"
	wattPerKW   = 1000
)

// chargerFlag is the --charger flag: the name of a type of charger, or
// nothing.
type chargerFlag struct {
	kind charger.Type
}

// String returns the name, or nothing.
func (c *chargerFlag) String() string { return c.kind.Name }

// Type names the value in the help.
func (*chargerFlag) Type() string { return "name" }

// Set takes a name of the list, or nothing for the hardware of the profile.
func (c *chargerFlag) Set(name string) error {
	if name == "" {
		c.kind = charger.Type{} //nolint:exhaustruct_v5 // no type

		return nil
	}

	kind, err := charger.Find(name)
	if err != nil {
		return fmt.Errorf("%w; vevse charger list prints them", err)
	}

	c.kind = kind

	return nil
}

// Choices returns what the form of the terminal interface offers.
func (*chargerFlag) Choices() []tui.Choice {
	all := charger.All()
	choices := make([]tui.Choice, noEnd, header+len(all))
	choices = append(choices, tui.Choice{
		Value: "", About: "The hardware that the profile says",
	})

	for _, kind := range all {
		choices = append(choices, tui.Choice{
			Value: kind.Name, About: fmt.Sprintf(
				"%d × %.1f kW, %g A, %s. %s", kind.EVSEs,
				kind.PowerW()/wattPerKW, kind.MaxCurrentA,
				kind.ConnectorType, kind.About),
		})
	}

	return choices
}

func (c *chargerFlag) flag(cmd *cobra.Command) {
	cmd.Flags().Var(c, flagCharger,
		"type of charger, such as home-7kw, in place of the hardware and "+
			"the model in the profile; vevse charger list prints them")
}

// fill puts the type in a profile, and reports whether there is one.
func (c *chargerFlag) fill(prof *vevseapi.Profile) bool {
	if c.kind.Name == "" {
		return false
	}

	prof.Evses = int32(c.kind.EVSEs) //nolint:gosec // EVSEs are few
	prof.ConnectorType = c.kind.ConnectorType
	prof.MaxCurrentA = c.kind.MaxCurrentA
	prof.Phases = int32(c.kind.Phases) //nolint:gosec // 1 or 3
	prof.DcPowerW = c.kind.DCPowerW
	prof.DcVoltageV = c.kind.DCVoltageV
	prof.Model = c.kind.Name

	return true
}

// chargerJSON is a type of charger as JSON.
//
//nolint:tagliatelle // as the names of the .proto file
type chargerJSON struct {
	Name          string  `json:"name"`
	About         string  `json:"about"`
	EVSEs         int     `json:"evses"`
	ConnectorType string  `json:"connector_type"`
	MaxCurrentA   float64 `json:"max_current_a"`
	Phases        int     `json:"phases"` // 0 for DC, as SupplyPhases of OCPP
	DCVoltageV    float64 `json:"dc_voltage_v,omitempty"`
	PowerW        float64 `json:"power_w"`
}

func newChargerCmd(opts *options) *cobra.Command {
	group := newGroup(flagCharger, "Show the ready-made types of charger",
		"charger list prints the types of charger that --charger takes: for "+
			"the home, the street, the workplace and a depot, "+
			"and DC chargers. The power is that of each EVSE.")

	group.AddCommand(&cobra.Command{
		Use: cmdList, Args: cobra.NoArgs,
		Short: "List the types of charger; it needs no server",
		RunE: func(*cobra.Command, []string) error {
			all := charger.All()
			lines := make([]string, noKind, len(all)+header)
			lines = append(lines,
				"CHARGER\tEVSES\tCONNECTOR\tCURRENT\tPHASES\tPOWER\tWHAT")
			kinds := make([]chargerJSON, noKind, len(all))

			for _, kind := range all {
				lines = append(lines, fmt.Sprintf(
					"%s\t%d\t%s\t%g A\t%s\t%.1f kW\t%s", kind.Name,
					kind.EVSEs, kind.ConnectorType, kind.MaxCurrentA,
					phaseText(kind), kind.PowerW()/wattPerKW, kind.About))
				kinds = append(kinds, chargerJSON{
					Name: kind.Name, About: kind.About, EVSEs: kind.EVSEs,
					ConnectorType: kind.ConnectorType,
					MaxCurrentA:   kind.MaxCurrentA,
					Phases:        acPhases(kind),
					DCVoltageV:    kind.DCVoltageV, PowerW: kind.PowerW(),
				})
			}

			return opts.print(table(lines), kinds)
		},
	})

	return group
}

// phaseText is what the table says about the phases: "DC" without any.
func phaseText(kind charger.Type) string {
	if kind.IsDC() {
		return "DC"
	}

	return strconv.Itoa(kind.Phases)
}

// acPhases returns the phases that a car sees: none with DC.
func acPhases(kind charger.Type) int {
	const none = 0

	if kind.IsDC() {
		return none
	}

	return kind.Phases
}
