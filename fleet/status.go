// SPDX-License-Identifier: MIT

package fleet

import (
	"cmp"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/evcorehq/virtual-evse/internal/ocpplog"
	"github.com/evcorehq/virtual-evse/machine"
	"github.com/evcorehq/virtual-evse/profile"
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
	// Seed fixes the random versions, cars and events. The same plan with
	// the same seed has the same ones.
	Seed uint64
	// Machine is the last known load of the machine, zero without a guard.
	Machine machine.Load
	// Stations holds every station, in order.
	Stations []StationStatus
	// Answers says how the CSMS answered, sorted by OCPP version and
	// action.
	Answers []Answers
	// Cars says how the sessions of each car ended, in the order of the
	// plan. It is empty when the plan has no cars.
	Cars []CarStatus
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
	// Car is the name of the car of that session, empty when the plan has
	// no cars.
	Car string
	// Completed counts the sessions whose transaction the CSMS accepted at
	// the start and answered at the end: StartTransaction and
	// StopTransaction in OCPP 1.6, TransactionEvent in 2.0.1 and 2.1.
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

// CarStatus counts the sessions of one car. The counts mean the same as in
// [StationStatus].
type CarStatus struct {
	Name                     string
	Completed, Failed, Ended int
}

// Answers says how the CSMS answered one kind of request of the stations that
// speak one OCPP version.
type Answers struct {
	// OCPPVersion is the version of the stations.
	OCPPVersion profile.Version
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

type answersKey struct {
	version profile.Version
	action  string
}

// records holds what the stations of a fleet share.
type records struct {
	mu      sync.Mutex
	answers map[answersKey]Answers
	cars    map[string]CarStatus // by name
	log     []Entry
}

// charged adds the result of one session to its car.
func (r *records) charged(result CarStatus) {
	r.mu.Lock()
	defer r.mu.Unlock()

	sum := r.cars[result.Name]
	sum.Completed += result.Completed
	sum.Failed += result.Failed
	sum.Ended += result.Ended
	r.cars[result.Name] = sum
}

// carsOf returns what the sessions of each car came to.
func (r *records) carsOf(cars []Car) []CarStatus {
	r.mu.Lock()
	defer r.mu.Unlock()

	list := make([]CarStatus, len(cars))

	for index, car := range cars {
		list[index] = r.cars[car.Name]
		list[index].Name = car.Name
	}

	return list
}

func (r *records) answered(
	version profile.Version,
	exchange ocpplog.Exchange,
) {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := answersKey{version: version, action: exchange.Action}
	answers := r.answers[key]
	answers.OCPPVersion, answers.Action = version, exchange.Action
	answers.Count++
	answers.Total += exchange.Took
	answers.Longest = max(answers.Longest, exchange.Took)

	if !exchange.Passed {
		answers.Refused++
	}

	r.answers[key] = answers
}

func (r *records) note(stationID, text string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.log = append(r.log, Entry{
		Time: time.Now(), StationID: stationID, Text: text,
	})
	r.log = r.log[max(none, len(r.log)-logSize):]
}

// snapshot returns copies of the answers, in order, and of the log.
func (r *records) snapshot() ([]Answers, []Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()

	answers := slices.SortedFunc(maps.Values(r.answers),
		func(one, other Answers) int {
			return cmp.Or(cmp.Compare(one.OCPPVersion, other.OCPPVersion),
				cmp.Compare(one.Action, other.Action))
		})

	return answers, slices.Clone(r.log)
}
