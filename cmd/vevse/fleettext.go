// SPDX-License-Identifier: MIT

package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/protobuf/encoding/protojson"
)

// Layout of the tables.
const (
	minWidth  = 0
	tabWidth  = 8
	padding   = 2
	padChar   = ' '
	noFlags   = 0
	header    = 1
	roundTime = time.Millisecond
)

// totals sums up a fleet.
type totals struct {
	completed, failed, ended int32
	// up counts the stations that run, and down those that failed.
	up, down int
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
		case fleet.Idle, fleet.Charging, fleet.Done:
			sum.up++
		default: // not up yet
		}
	}

	return sum
}

// printFleet writes the state: text as is, or a JSON object with the names
// of the .proto file.
func (o *options) printFleet(state *vevseapi.Fleet, text string) error {
	//nolint:exhaustruct_v5 // the other options are off
	data, err := protojson.MarshalOptions{
		UseProtoNames: true, EmitDefaultValues: true,
	}.Marshal(state)
	if err != nil {
		return fmt.Errorf("encode output: %w", err)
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

	if state.GetSeed() != noSeed {
		text += fmt.Sprintf("\nseed of the random events: %d", state.GetSeed())
	}

	if len(state.GetAnswers()) == minWidth {
		return text
	}

	lines := []string{"ANSWERS OF THE CSMS\tCOUNT\tREFUSED\tAVERAGE\tLONGEST"}

	for _, one := range state.GetAnswers() {
		lines = append(lines, fmt.Sprintf("%s\t%d\t%d\t%s\t%s",
			one.GetAction(), one.GetCount(), one.GetRefused(),
			one.GetAverage().AsDuration().Round(roundTime),
			one.GetLongest().AsDuration().Round(roundTime)))
	}

	return text + "\n\n" + table(lines)
}

// statusText returns a line per station, and the summary.
func statusText(state *vevseapi.Fleet) string {
	lines := make([]string, minWidth, header+len(state.GetStations()))
	lines = append(lines,
		"STATION\tSTATE\tSESSION\tCOMPLETED\tFAILED\tENDED\tSTEP\tERROR")

	for _, one := range state.GetStations() {
		lines = append(lines, fmt.Sprintf("%s\t%s\t%d\t%d\t%d\t%d\t%s\t%s",
			one.GetStationId(), one.GetState(), one.GetSession(),
			one.GetCompleted(), one.GetFailed(), one.GetEnded(),
			one.GetStep(), one.GetError()))
	}

	return fmt.Sprintf("%s\n\nspeed: %dx\n%s", table(lines),
		state.GetSpeed(), summaryText(state))
}
