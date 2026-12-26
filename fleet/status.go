// SPDX-License-Identifier: MIT

package fleet

import (
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/evcorehq/virtual-evse/internal/ocpplog"
	"github.com/evcorehq/virtual-evse/machine"
)

// State is what a station of a fleet does.
type State string

// The states of a station.
const (
	// Waiting stations have not started yet.
	Waiting State = "waiting"
	// Starting stations boot.
	Starting State = "starting"
	// Idle stations are up and have no script.
	Idle State = "idle"
	// Charging stations run a session, from the first line of the script
	// on.
	Charging State = "charging"
	// Done stations have run all their sessions.
	Done State = "done"
	// Failed stations did not start, or stopped.
	Failed State = "failed"
	// Stopped stations were stopped, or never started, since the machine
	// was too busy.
	Stopped State = "stopped"
)

// Status is a snapshot of a fleet.
type Status struct {
	// Started is when [Fleet.Run] began.
	Started time.Time
	// Finished is true once every station is done, failed or stopped.
	Finished bool
	// Speed is the speed of the scripts.
	Speed int
	// Sessions is the number of sessions per station, 0 for no end.
	Sessions int
	// Seed fixes the random events. The same plan with the same seed has
	// the same events.
	Seed uint64
	// Machine is the last known load of the machine, zero without a guard.
	Machine machine.Load
	// Stations holds every station, in order.
	Stations []StationStatus
	// Answers says how the CSMS answered, sorted by action.
	Answers []Answers
	// Log holds the last things that happened, oldest first.
	Log []Entry
}

// StationStatus is the state of one station.
type StationStatus struct {
	Identity

	// State is what the station does.
	State State
	// Step is the line of the script that runs.
	Step string
	// Session is the number of the current or last session, from 1.
	Session int
	// Completed counts the sessions whose StartTransaction was accepted and
	// whose StopTransaction was answered.
	Completed int
	// Failed counts the sessions in which a step failed or one of these
	// messages is missing.
	Failed int
	// Ended counts the sessions that an event, such as a reboot, ended
	// early.
	Ended int
	// Error says why the station, or its last failed session, failed.
	Error string
}

// Answers says how the CSMS answered one kind of request.
type Answers struct {
	// Action is the OCPP action, such as "StartTransaction".
	Action string
	// Count is the number of answers.
	Count int
	// Refused counts the answers that are an error, are not valid, or
	// refuse the request.
	Refused int
	// Total is the sum of the times to an answer, and Longest the longest
	// of them, as the station saw it.
	Total, Longest time.Duration
}

// Average returns the average time to an answer.
func (a Answers) Average() time.Duration {
	if a.Count == none {
		return none
	}

	return a.Total / time.Duration(a.Count)
}

// Entry is one thing that happened in a fleet.
type Entry struct {
	Time      time.Time
	StationID string
	Text      string
}

// logSize is the number of entries that a fleet keeps.
const logSize = 200

// records holds what the stations of a fleet share.
type records struct {
	mu      sync.Mutex
	answers map[string]Answers
	log     []Entry
}

func (r *records) answered(exchange ocpplog.Exchange) {
	r.mu.Lock()
	defer r.mu.Unlock()

	answers := r.answers[exchange.Step]
	answers.Action = exchange.Step
	answers.Count++
	answers.Total += exchange.Took
	answers.Longest = max(answers.Longest, exchange.Took)

	if !exchange.Passed {
		answers.Refused++
	}

	r.answers[exchange.Step] = answers
}

func (r *records) note(stationID, text string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.log = append(r.log, Entry{
		Time: time.Now(), StationID: stationID, Text: text,
	})
	r.log = r.log[max(none, len(r.log)-logSize):]
}

// snapshot returns copies of the answers, by action, and of the log.
func (r *records) snapshot() ([]Answers, []Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()

	answers := make([]Answers, none, len(r.answers))
	for _, action := range slices.Sorted(maps.Keys(r.answers)) {
		answers = append(answers, r.answers[action])
	}

	return answers, slices.Clone(r.log)
}
