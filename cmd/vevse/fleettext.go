// SPDX-License-Identifier: MIT

package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// Layout of the tables.
const (
	minWidth  = 0
	tabWidth  = 8
	padding   = 2
	padChar   = ' '
	noFlags   = 0
	header    = 1
	oneGroup  = 1
	emptyLine = "\n\n"
	roundTime = time.Millisecond
)

// totals sums up a fleet.
type totals struct {
	completed, failed, ended int32
	// up counts the stations that run, down those that failed, and stopped
	// those that the guard gave up.
	up, down, stopped int
}

func totalsOf(state *vevseapi.Fleet) totals {
	var sum totals

	for _, one := range state.GetStations() {
		sum.completed += one.GetCompleted()
		sum.failed += one.GetFailed()
		sum.ended += one.GetEnded()

		//nolint:exhaustive // see default
		switch fleet.State(one.GetState()) {
		case fleet.Failed:
			sum.down++
		case fleet.Stopped:
			sum.stopped++
		case fleet.Idle, fleet.Charging, fleet.Done:
			sum.up++
		default: // not up yet
		}
	}

	return sum
}

// printProto writes an answer of the server: text as is, or a JSON object
// with the names of the .proto file.
func (o *options) printProto(answer proto.Message, text string) error {
	//nolint:exhaustruct_v5 // the other options are off
	data, err := protojson.MarshalOptions{
		UseProtoNames: true, EmitDefaultValues: true,
	}.Marshal(answer)
	if err != nil {
		return fmt.Errorf(wrapEncode, errFailed, err)
	}

	return o.print(text, json.RawMessage(data))
}

// table lines up the columns of tab-separated lines.
func table(lines []string) string {
	var text strings.Builder

	writer := tabwriter.NewWriter(&text, minWidth, tabWidth, padding, padChar,
		noFlags)
	_, _ = fmt.Fprintln(writer, strings.Join(lines, "\n")) // see Builder
	_ = writer.Flush()

	return strings.TrimRight(text.String(), "\n")
}

// summaryText returns the counts and the answer times.
func summaryText(state *vevseapi.Fleet) string {
	sum := totalsOf(state)
	text := fmt.Sprintf("stations: %d up, %d failed, %d in all\n"+
		"sessions: %d completed, %d failed, %d ended by an event",
		sum.up, sum.down, len(state.GetStations()),
		sum.completed, sum.failed, sum.ended)

	if sum.stopped > minWidth {
		text += fmt.Sprintf("\nstopped to protect the machine: %d stations",
			sum.stopped)
	}

	if state.GetMachine() != nil {
		text += "\nmachine: " + machineText(state.GetMachine())
	}

	if state.GetSeed() != noSeed {
		text += fmt.Sprintf("\nseed: %d", state.GetSeed())
	}

	text += versionsText(state) + carsText(state)

	if len(state.GetAnswers()) == minWidth {
		return text
	}

	lines := []string{
		"ANSWERS OF THE CSMS\tOCPP\tCOUNT\tREFUSED\tAVERAGE\tLONGEST",
	}

	for _, one := range state.GetAnswers() {
		lines = append(lines, fmt.Sprintf("%s\t%s\t%d\t%d\t%s\t%s",
			one.GetAction(), one.GetOcppVersion(),
			one.GetCount(), one.GetRefused(),
			one.GetAverage().AsDuration().Round(roundTime),
			one.GetLongest().AsDuration().Round(roundTime)))
	}

	return text + emptyLine + table(lines)
}

// versionsText returns a table with the counts of each OCPP version, or
// nothing when all stations speak the same one.
func versionsText(state *vevseapi.Fleet) string {
	groups := map[string][]*vevseapi.FleetStation{}

	for _, one := range state.GetStations() {
		version := one.GetOcppVersion()
		groups[version] = append(groups[version], one)
	}

	if len(groups) <= oneGroup {
		return ""
	}

	lines := []string{"OCPP\tSTATIONS\tCOMPLETED\tFAILED\tENDED"}

	for _, version := range slices.Sorted(maps.Keys(groups)) {
		//nolint:exhaustruct_v5 // the stations are all that counts
		sum := totalsOf(&vevseapi.Fleet{Stations: groups[version]})
		lines = append(lines, fmt.Sprintf("%s\t%d\t%d\t%d\t%d", version,
			len(groups[version]), sum.completed, sum.failed, sum.ended))
	}

	return emptyLine + table(lines)
}

// lastText returns the summary of a fleet that stopped, with the last error of
// each station.
func lastText(state *vevseapi.Fleet) string {
	lines := []string{"STATION\tOCPP\tLAST ERROR"}

	for _, one := range state.GetStations() {
		if one.GetError() != "" {
			lines = append(lines, fmt.Sprintf("%s\t%s\t%s",
				one.GetStationId(), one.GetOcppVersion(), one.GetError()))
		}
	}

	if len(lines) == header {
		return summaryText(state)
	}

	return summaryText(state) + emptyLine + table(lines)
}

// carsText returns a table with the counts of each car, or nothing without
// cars.
func carsText(state *vevseapi.Fleet) string {
	if len(state.GetCars()) == minWidth {
		return ""
	}

	lines := []string{"CAR\tCOMPLETED\tFAILED\tENDED"}

	for _, car := range state.GetCars() {
		lines = append(lines, fmt.Sprintf("%s\t%d\t%d\t%d", car.GetName(),
			car.GetCompleted(), car.GetFailed(), car.GetEnded()))
	}

	return emptyLine + table(lines)
}

// machineText returns the load of the machine.
func machineText(now *vevseapi.Machine) string {
	const gigabyte = 1 << 30

	return fmt.Sprintf("%d CPUs at %d%%, %.1f of %.1f GB memory free",
		now.GetCpus(), now.GetCpuPercent(),
		float64(now.GetFreeBytes())/gigabyte,
		float64(now.GetMemoryBytes())/gigabyte)
}

// statusText returns a line per station, and the summary.
func statusText(state *vevseapi.Fleet) string {
	lines := make([]string, minWidth, header+len(state.GetStations()))
	lines = append(lines,
		"STATION\tOCPP\tSTATE\tSESSION\tCAR\tCOMPLETED\tFAILED\tENDED\t"+
			"STEP\tERROR")

	for _, one := range state.GetStations() {
		lines = append(lines, fmt.Sprintf(
			"%s\t%s\t%s\t%d\t%s\t%d\t%d\t%d\t%s\t%s",
			one.GetStationId(), one.GetOcppVersion(), one.GetState(),
			one.GetSession(), cmp.Or(one.GetCar(), "-"),
			one.GetCompleted(), one.GetFailed(), one.GetEnded(),
			one.GetStep(), one.GetError()))
	}

	return fmt.Sprintf("%s\n\nspeed: %dx\n%s", table(lines),
		state.GetSpeed(), summaryText(state))
}
