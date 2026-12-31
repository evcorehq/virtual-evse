//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package fleet_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/fault"
	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/machine"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/station"
)

// The fleet tests run on a fake clock (testing/synctest) and on fake
// stations, which write the OCPP messages that EVerest and a CSMS would.

const (
	owner     = "evcore"
	plainURL  = "ws://csms/"
	bothDone  = "done: 2 completed, 0 failed, 0 ended"
	comma     = ", "
	csmsDelay = 100 * time.Millisecond
	firstID   = "cp001"
	secondID  = "cp002"
	oneDone   = "done: 1 completed, 0 failed, 0 ended"
	normal    = 1
	once      = 1
	fast      = 10
	twoTimes  = 2
	never     = 0
	unplug    = "unplug"
	resume    = "resume"
	reboot    = "reboot"
	// oneFailed is the start of a line of a station whose only session failed.
	oneFailed = "done: 0 completed, 1 failed, 0 ended: "
	plugIn    = "plug-in"
	pause     = "pause"
	queue     = 1000

	blocked          = "Blocked"
	transactionEvent = "TransactionEvent"
	charge           = "plug-in\ntoken\nwait 10m\nunplug"
)

var errLaunch = errors.New("no container")

// csms says how the fake CSMS answers.
type csms struct {
	startStatus string // the status of the token in the answer to the start
	laterStatus string // the same for a TransactionEvent after it, or empty
	boot, stop  string // the payloads of the answers, empty for no answer
}

func friendly() csms {
	return csms{
		startStatus: "Accepted", laterStatus: "",
		boot: `{"currentTime":"2026-12-25T00:00:00Z","interval":300,` +
			`"status":"Accepted"}`,
		stop: `{}`,
	}
}

// fakeStation is a station and its CSMS.
type fakeStation struct {
	csms    csms
	version profile.Version

	mu       sync.Mutex
	messages chan station.Message
	closed   bool
	done     []string
	sent     int
	open     int // the transaction that runs, or never
	failNext string
	bootTime time.Duration // how long a reboot takes
}

func newFake(answers csms, version profile.Version) *fakeStation {
	fake := &fakeStation{
		csms: answers, version: version, mu: sync.Mutex{},
		messages: make(chan station.Message, queue),
		closed:   false, done: nil, sent: never, open: never, failNext: "",
		bootTime: never,
	}

	request := `{"chargePointModel":"m","chargePointVendor":"v"}`
	if version != profile.OCPP16 {
		request = `{"chargingStation":{"model":"m","vendorName":"v"},` +
			`"reason":"PowerUp"}`
	}

	fake.call("BootNotification", request, answers.boot)

	return fake
}

func nothing() {}

func (f *fakeStation) PlugIn(int) error { return f.act(plugIn, nothing) }

func (f *fakeStation) Unplug(int) error {
	return f.act(unplug, f.stopTransaction)
}

func (f *fakeStation) SetDemand(_ int, demand carsim.Demand) error {
	return f.act(fmt.Sprintf("demand %v", demand.CurrentA), nothing)
}

func (f *fakeStation) Pause(int) error    { return f.act(pause, nothing) }
func (f *fakeStation) Resume(int) error   { return f.act(resume, nothing) }
func (f *fakeStation) CarFault(int) error { return f.act("car-fault", nothing) }

func (f *fakeStation) RaiseFault(_ int, kind fault.Fault) error {
	return f.act("fault "+string(kind), nothing)
}

func (f *fakeStation) ClearFault(_ int, kind fault.Fault) error {
	return f.act("clear-fault "+string(kind), nothing)
}

func (f *fakeStation) DegradeNetwork(station.Network) error {
	return f.act("network-degrade", nothing)
}

func (f *fakeStation) NetworkDown() error {
	return f.act("network-down", nothing)
}

func (f *fakeStation) NetworkUp() error {
	return f.act("network-up", nothing)
}

func (f *fakeStation) PresentToken(_ int, token station.Token) error {
	return f.act("token "+token.Value, func() {
		if token.Value == "DEADBEEF" {
			f.call("Authorize", `{"idTag":"DEADBEEF"}`,
				`{"idTagInfo":{"status":"Invalid"}}`)

			return
		}

		f.open = f.sent

		if f.version != profile.OCPP16 {
			f.event("Started", tokenAnswer(f.csms.startStatus))
			f.event("Updated", tokenAnswer(f.csms.laterStatus))

			return
		}

		f.call("StartTransaction", fmt.Sprintf(`{"connectorId":1,`+
			`"idTag":"%s","meterStart":0,"timestamp":`+
			`"2026-12-25T00:00:00Z"}`, token.Value),
			fmt.Sprintf(`{"idTagInfo":{"status":"%s"},"transactionId":%d}`,
				f.csms.startStatus, f.open))
	})
}

func tokenAnswer(status string) string {
	if status == "" {
		return `{}`
	}

	return fmt.Sprintf(`{"idTokenInfo":{"status":"%s"}}`, status)
}

func (f *fakeStation) Reboot(ctx context.Context) error {
	err := f.act(reboot, f.stopTransaction)
	if err != nil {
		f.stop() // the station stays off, and its messages end first
		time.Sleep(time.Second)

		return err
	}

	f.mu.Lock()
	wait := f.bootTime
	f.mu.Unlock()

	select {
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck // a fake
	case <-time.After(wait):
		return nil
	}
}

func (*fakeStation) Events(
	ctx context.Context,
) (<-chan station.Event, error) {
	events := make(chan station.Event)

	context.AfterFunc(ctx, func() { close(events) })

	return events, nil
}

func (f *fakeStation) Messages(
	ctx context.Context,
) (<-chan station.Message, error) {
	context.AfterFunc(ctx, f.stop)

	return f.messages, nil
}

// event sends a TransactionEvent of the transaction that runs.
func (f *fakeStation) event(kind, answer string) {
	f.call(transactionEvent, fmt.Sprintf(`{"eventType":"%s","seqNo":0,`+
		`"timestamp":"2026-12-25T00:00:00Z","triggerReason":"Authorized",`+
		`"transactionInfo":{"transactionId":"T%d"}}`, kind, f.open), answer)
}

// call logs a request and its answer. An empty answer is none.
func (f *fakeStation) call(action, request, answer string) {
	if f.closed {
		return
	}

	f.sent++
	now := time.Now()

	f.messages <- station.Message{Time: now, Sent: true, Text: fmt.Sprintf(
		`[2,"%d","%s",%s]`, f.sent, action, request)}

	if answer != "" {
		f.messages <- station.Message{
			Time: now.Add(csmsDelay), Sent: false,
			Text: fmt.Sprintf(`[3,"%d",%s]`, f.sent, answer),
		}
	}
}

// act records an action. It fails once when the test asked for it.
func (f *fakeStation) act(name string, then func()) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.done = append(f.done, name)

	if f.failNext == name {
		f.failNext = ""

		return station.ErrNotRunning
	}

	then()

	return nil
}

func (f *fakeStation) stopTransaction() {
	if f.open == never {
		return
	}

	if f.version == profile.OCPP16 {
		f.call("StopTransaction", fmt.Sprintf(`{"meterStop":10,"timestamp":`+
			`"2026-12-25T00:10:00Z","transactionId":%d}`, f.open),
			f.csms.stop)
	} else {
		f.event("Ended", f.csms.stop)
	}

	f.open = never
}

// stop ends the message stream, as a station that stops does.
func (f *fakeStation) stop() {
	f.mu.Lock()
	defer f.mu.Unlock()

	if !f.closed {
		f.closed = true
		close(f.messages)
	}
}

func (f *fakeStation) actions() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return strings.Join(f.done, comma)
}

// bench is a fleet on fake stations.
type bench struct {
	*fleet.Fleet

	csms   csms
	mu     sync.Mutex
	fakes  map[string]*fakeStation
	urls   map[string]string // the CSMS address of each station
	launch error
	slow   time.Duration // how long a launch takes, set before the run
	load   machine.Load
	noLoad error
	// operator enrols the stations, nil for no enrolment.
	operator fleet.Operator
	profiles map[string]profile.Profile // that the stations started with
}

// look is how the fleet reads the machine.
func (b *bench) look(context.Context) (machine.Load, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.load, b.noLoad
}

// halt stops a station for the guard.
func (b *bench) halt(_ context.Context, stationID string) {
	b.fake(stationID).stop()
}

//nolint:ireturn // the fleet asks for the interface
func (b *bench) start(
	_ context.Context,
	prof profile.Profile,
) (fleet.Station, error) {
	time.Sleep(b.slow)

	b.mu.Lock()
	defer b.mu.Unlock()

	if b.launch != nil && prof.StationID == firstID {
		return nil, b.launch
	}

	fake := newFake(b.csms, prof.OCPPVersion)
	b.fakes[prof.StationID] = fake
	b.urls[prof.StationID] = prof.CSMSURL
	b.profiles[prof.StationID] = prof

	return fake, nil
}

func (b *bench) fake(stationID string) *fakeStation {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.fakes[stationID]
}

// station returns the state of one station.
func (b *bench) station(t *testing.T, stationID string) fleet.StationStatus {
	t.Helper()

	for _, one := range b.Status().Stations {
		if one.StationID == stationID {
			return one
		}
	}

	t.Fatalf("no station %s", stationID)

	return b.Status().Stations[never]
}

func testPlan(t *testing.T, text string, sessions int) fleet.Plan {
	t.Helper()

	var steps script.Script

	if text != "" {
		parsed, err := script.Parse(strings.NewReader(text))
		if err != nil {
			t.Fatal(err)
		}

		steps = parsed
	}

	const (
		stations    = 2
		maxCurrentA = 32
		oneEVSE     = 1
	)

	return fleet.Plan{
		Profile: profile.Profile{
			OCPPVersion: profile.OCPP16, StationID: "cp",
			CSMSURL:         plainURL,
			SecurityProfile: profile.SecurityProfileNone,
			EVSEs:           oneEVSE, ConnectorType: "cType2",
			MaxCurrentA: maxCurrentA, Vendor: owner,
			Phases:     profile.ThreePhases,
			DCPowerW:   never,
			DCVoltageV: never,
			Model:      "virtual-evse", FirmwareVersion: "0.1",
			BasicAuthPassword: "", MeterInterval: never,
			CSMSRootCA:       "",
			Certificate:      "",
			CertificateKey:   "",
			OrganizationName: "",
			CountryName:      "",
		},
		StationCA: nil,
		Enrolment: nil,
		Versions:  nil, RandomVersions: false, CSMSURLs: nil,
		Count: stations, Script: steps, Sessions: sessions,
		Cars: nil, Demand: carsim.Demand{CurrentA: never, Phases: never},
		Ramp: time.Minute, Speed: normal, Random: nil, Seed: never,
	}
}

// runFleet runs a fleet in the background and calls check in a synctest
// bubble.
func runFleet(
	t *testing.T,
	plan fleet.Plan,
	answers csms,
	launch error,
	check func(t *testing.T, group *bench),
) {
	t.Helper()
	runBench(t, plan, newBench(answers, launch), check)
}

// newBench returns a bench whose stations start at once.
func newBench(answers csms, launch error) *bench {
	return &bench{
		Fleet: nil, csms: answers, mu: sync.Mutex{},
		fakes: map[string]*fakeStation{}, launch: launch,
		urls: map[string]string{}, slow: never,
		load: machine.Load{
			CPUs: never, CPU: never, Memory: never, Free: never,
		},
		noLoad: nil, operator: nil, profiles: map[string]profile.Profile{},
	}
}

// runBench is runFleet for a bench that the test has set up.
func runBench(
	t *testing.T,
	plan fleet.Plan,
	group *bench,
	check func(t *testing.T, group *bench),
) {
	t.Helper()

	synctest.Test(t, func(t *testing.T) {
		var err error

		group.Fleet, err = fleet.New(fleet.Config{
			Plan: plan, Launch: group.start, Operator: group.operator,
			Machine: group.look, Stop: group.halt,
		})
		if err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(t.Context())

		var running sync.WaitGroup

		running.Go(func() { group.Run(ctx) })

		check(t, group)
		cancel()
		running.Wait()
	})
}

// want compares the state of a station.
func (b *bench) want(t *testing.T, stationID, want string) {
	t.Helper()

	got := b.station(t, stationID)

	text := fmt.Sprintf("%s: %d completed, %d failed, %d ended", got.State,
		got.Completed, got.Failed, got.Ended)
	if got.Error != "" {
		text += ": " + got.Error
	}

	if text != want {
		t.Errorf("%s is %s\nwant %s", stationID, text, want)
	}
}

// wantActions compares what a station was told to do.
func (b *bench) wantActions(t *testing.T, stationID, want string) {
	t.Helper()

	got := b.fake(stationID).actions()
	if got != want {
		t.Errorf("%s did %s\nwant %s", stationID, got, want)
	}
}

// do does an action by hand.
func (b *bench) do(t *testing.T, text string, stationIDs ...string) {
	t.Helper()

	err := b.Do(t.Context(), stepOf(t, text), stationIDs...)
	if err != nil {
		t.Errorf("%s: %v", text, err)
	}
}

// after lets the fake time pass.
func after(wait time.Duration) {
	time.Sleep(wait)
	synctest.Wait()
}

func TestRun_everyStationRunsItsSessions(t *testing.T) {
	t.Parallel()

	runFleet(t, testPlan(t, charge, twoTimes), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)

			group.want(t, firstID, "charging: 0 completed, 0 failed, 0 ended")
			group.want(t, secondID, "waiting: 0 completed, 0 failed, 0 ended")

			if got := group.station(t, firstID).Step; got != "wait 10m0s" {
				t.Errorf("step = %q", got)
			}

			after(time.Hour)

			for _, stationID := range []string{firstID, secondID} {
				group.want(t, stationID,
					bothDone)
			}

			group.wantActions(t, secondID, "plug-in, token EC000002, "+
				"unplug, plug-in, token EC000002, unplug")

			if !group.Status().Finished {
				t.Error("the fleet has not finished")
			}

			checkAnswers(t, group.Status().Answers)
		})
}

func checkAnswers(t *testing.T, answers []fleet.Answers) {
	t.Helper()

	counts := make([]string, len(answers))

	for index, one := range answers {
		counts[index] = fmt.Sprintf("%s %d", one.Action, one.Count)

		if one.Refused != never || one.Average() != csmsDelay ||
			one.Longest != csmsDelay {
			t.Errorf("%+v, want %s each", one, csmsDelay)
		}
	}

	const want = "BootNotification 2, StartTransaction 4, StopTransaction 4"

	if got := strings.Join(counts, comma); got != want {
		t.Errorf("answers = %s, want %s", got, want)
	}
}

func TestSetSpeed_shortensTheWaits(t *testing.T) {
	t.Parallel()

	const tenth = 90 * time.Second

	runFleet(t, testPlan(t, charge, normal), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)

			err := group.SetSpeed(fast)
			if err != nil {
				t.Fatal(err)
			}

			after(tenth)
			group.want(t, firstID, oneDone)
		})
}

func TestRun_countsFailedSessions(t *testing.T) {
	t.Parallel()

	refusing, mute := friendly(), friendly()
	refusing.startStatus = blocked
	mute.stop = ""

	for want, answers := range map[string]csms{
		"the CSMS refused StartTransaction: sent, answered Blocked": refusing,
		"no answer to the end of the transaction":                   mute,
	} {
		runFleet(t, testPlan(t, charge, normal), answers, nil,
			func(t *testing.T, group *bench) {
				t.Helper()
				after(time.Hour)
				group.want(t, firstID,
					oneFailed+want)
			})
	}
}

func versionsPlan(t *testing.T) fleet.Plan {
	t.Helper()

	plan := testPlan(t, charge, twoTimes)
	plan.Versions = []profile.Version{
		profile.OCPP16, profile.OCPP201, profile.OCPP21,
	}
	plan.Count = len(plan.Versions)

	return plan
}

func TestRun_mixedVersions(t *testing.T) {
	t.Parallel()

	runFleet(t, versionsPlan(t), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Hour)

			for _, one := range group.Status().Stations {
				group.want(t, one.StationID,
					bothDone)
			}

			now := group.Status()
			answers := make([]string, len(now.Answers))

			for index, one := range now.Answers {
				answers[index] = fmt.Sprintf("%s %s %d",
					one.OCPPVersion, one.Action, one.Count)
			}

			const want = "1.6 BootNotification 1, 1.6 StartTransaction 2, " +
				"1.6 StopTransaction 2, 2.0.1 BootNotification 1, " +
				"2.0.1 TransactionEvent 6, 2.1 BootNotification 1, " +
				"2.1 TransactionEvent 6"

			if got := strings.Join(answers, comma); got != want {
				t.Errorf("answers = %s\nwant %s", got, want)
			}
		})
}

// Each session has the car that the seed gives it, with its own demand.
func TestRun_cars(t *testing.T) {
	t.Parallel()

	const (
		sessions, seed          = 6, 3
		small, big              = "small", "big"
		smallShare, sharedOfBig = 60, 40
	)

	plan := testPlan(t, "", sessions)
	plan.Seed = seed
	plan.Demand = carsim.Demand{CurrentA: fast, Phases: carsim.ThreePhases}
	plan.Cars = []fleet.Car{
		{
			Name: small, Share: smallShare,
			Script: testPlan(t, charge, once).Script,
		},
		{
			Name: big, Share: sharedOfBig,
			Script: testPlan(t, "demand 32 3\n"+charge, once).Script,
		},
	}

	runFleet(t, plan, friendly(), nil, func(t *testing.T, group *bench) {
		t.Helper()
		after(time.Second)

		// The fake clock stands in the first session.
		isSmall := group.station(t, firstID).Car == small

		after(sessions * time.Hour)

		done := group.fake(firstID).actions() + comma +
			group.fake(secondID).actions()
		if strings.HasPrefix(done, "demand 10, plug-in") != isSmall {
			t.Errorf("the first car is wrong: %s", done)
		}

		bigs := strings.Count(done, "demand 10, demand 32, plug-in")
		smalls := strings.Count(done, "demand 10, plug-in")
		want := []fleet.CarStatus{
			{Name: small, Completed: smalls, Failed: never, Ended: never},
			{Name: big, Completed: bigs, Failed: never, Ended: never},
		}

		if got := group.Status().Cars; !slices.Equal(got, want) ||
			smalls == never || bigs == never ||
			smalls+bigs != plan.Count*sessions {
			t.Errorf("cars = %+v, want %+v", got, want)
		}
	})
}

// A failed session names its car.
func TestRun_failedCar(t *testing.T) {
	t.Parallel()

	const share = 100

	plan := testPlan(t, "", once)
	plan.Demand = carsim.Demand{CurrentA: fast, Phases: carsim.ThreePhases}
	plan.Cars = []fleet.Car{{
		Name: "van", Share: share, Script: testPlan(t, charge, once).Script,
	}}

	answers := friendly()
	answers.startStatus = blocked

	runFleet(t, plan, answers, nil, func(t *testing.T, group *bench) {
		t.Helper()
		after(time.Hour)

		if got := group.station(t, firstID).Error; !strings.HasPrefix(got,
			"van: ") {
			t.Errorf("error = %q, want the car first", got)
		}

		if got := group.Status().Cars[never].Failed; got != plan.Count {
			t.Errorf("%d failed sessions, want %d", got, plan.Count)
		}
	})
}

// The stations of one version can have a CSMS address of their own.
func TestRun_addressOfAVersion(t *testing.T) {
	t.Parallel()

	const own = "ws://new/"

	plan := versionsPlan(t)
	shared := plan.Profile.CSMSURL
	plan.CSMSURLs = map[profile.Version]string{profile.OCPP201: own}
	want := map[string]string{
		firstID: shared, secondID: own, thirdID: shared,
	}

	runFleet(t, plan, friendly(), nil, func(t *testing.T, group *bench) {
		t.Helper()
		after(time.Hour)

		group.mu.Lock()
		defer group.mu.Unlock()

		if !maps.Equal(group.urls, want) {
			t.Errorf("addresses = %v, want %v", group.urls, want)
		}
	})
}

// A CSMS can refuse the token of an OCPP 2.x transaction at its start, or
// while it runs.
func TestRun_refusedEvents(t *testing.T) {
	t.Parallel()

	early, late := friendly(), friendly()
	early.startStatus = blocked
	late.laterStatus = blocked

	for name, answers := range map[string]csms{
		"at the start": early, "later": late,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runFleet(t, versionsPlan(t), answers, nil, wantRefusedEvents)
		})
	}
}

func wantRefusedEvents(t *testing.T, group *bench) {
	t.Helper()
	after(time.Hour)

	for _, stationID := range []string{secondID, thirdID} {
		group.want(t, stationID, "done: 0 completed, 2 failed, "+
			"0 ended: the CSMS refused TransactionEvent: "+
			"sent, answered Blocked")
	}
}

// A refused session ends with its script: no message can save it.
func TestRun_refusedDoesNotWait(t *testing.T) {
	t.Parallel()

	const scriptAndPause = 10*time.Minute + 30*time.Second

	refusing := friendly()
	refusing.startStatus = blocked

	runFleet(t, testPlan(t, charge, once), refusing, nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(scriptAndPause)
			group.want(t, firstID, oneFailed+
				"the CSMS refused StartTransaction: sent, answered Blocked")
		})
}

// doSoon does an action at the first station as soon as it is up.
func (b *bench) doSoon(t *testing.T, step script.Step) {
	t.Helper()

	err := fleet.ErrNotUp
	for errors.Is(err, fleet.ErrNotUp) {
		err = b.Do(t.Context(), step, firstID)
	}

	if err != nil {
		t.Error(err)
	}
}

// An action by hand can come at any moment of a start.
func TestDo_whileTheStationStarts(t *testing.T) {
	t.Parallel()

	const callers = 4

	runFleet(t, testPlan(t, charge, once), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()

			var calling sync.WaitGroup

			step := stepOf(t, resume)

			for range callers {
				calling.Go(func() { group.doSoon(t, step) })
			}

			calling.Wait()
		})
}

func TestDo_beforeTheStationIsUp(t *testing.T) {
	t.Parallel()

	const launch = 20 * time.Second

	slow := newBench(friendly(), nil)
	slow.slow = launch

	runBench(t, testPlan(t, charge, once), slow,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(launch - time.Second)

			err := group.Do(t.Context(), stepOf(t, resume), firstID)
			if !errors.Is(err, fleet.ErrNotUp) {
				t.Errorf("during the launch: got %v, want ErrNotUp", err)
			}

			after(time.Minute)

			err = group.Do(t.Context(), stepOf(t, resume), firstID)
			if err != nil {
				t.Errorf("after the launch: %v", err)
			}
		})
}

// The refusal counts also when another transaction of the session went well.
func TestRun_refusedAfterAGoodTransaction(t *testing.T) {
	t.Parallel()

	plan := versionsPlan(t)
	plan.Script = append(plan.Script, plan.Script...)
	plan.Sessions = normal

	runFleet(t, plan, friendly(), nil, func(t *testing.T, group *bench) {
		t.Helper()
		after(csmsDelay * queue * twoTimes) // in the first charge of all

		fake := group.fake(secondID)

		fake.mu.Lock()
		fake.csms.laterStatus = blocked
		fake.mu.Unlock()

		for _, stationID := range []string{firstID, thirdID} {
			fake = group.fake(stationID)

			fake.mu.Lock()
			fake.csms.startStatus = blocked
			fake.mu.Unlock()
		}

		after(time.Hour)

		for stationID, action := range map[string]string{
			firstID: "StartTransaction", secondID: transactionEvent,
			thirdID: transactionEvent,
		} {
			group.want(t, stationID, oneFailed+
				"the CSMS refused "+action+": sent, answered Blocked")
		}
	})
}

func TestRun_goesOnAfterAFailedStep(t *testing.T) {
	t.Parallel()

	runFleet(t, testPlan(t, "wait 1m\n"+charge, twoTimes), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)

			fake := group.fake(firstID)

			fake.mu.Lock()
			fake.failNext = "token EC000001"
			fake.mu.Unlock()

			after(time.Hour)

			group.want(t, firstID, "done: 1 completed, 1 failed, 0 ended: "+
				"line 3: token: "+station.ErrNotRunning.Error())
			group.wantActions(t, firstID, "plug-in, token EC000001, "+
				"unplug, plug-in, token EC000001, unplug")
		})
}

func TestRun_failedStations(t *testing.T) {
	t.Parallel()

	runFleet(t, testPlan(t, charge, normal), friendly(), errLaunch,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Minute)
			group.fake(secondID).stop()
			after(time.Second)

			group.want(t, firstID,
				"failed: 0 completed, 0 failed, 0 ended: no container")
			group.want(t, secondID,
				"failed: 0 completed, 0 failed, 0 ended: the station stopped")

			if !group.Status().Finished {
				t.Error("a fleet without stations has not finished")
			}

			err := group.Do(t.Context(), stepOf(t, unplug), firstID)
			if !errors.Is(err, fleet.ErrNotUp) {
				t.Errorf("action on a failed station: %v", err)
			}
		})
}

func TestRun_noAcceptedBoot(t *testing.T) {
	t.Parallel()

	silent := friendly()
	silent.boot = ""

	runFleet(t, testPlan(t, charge, normal), silent, nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Hour)
			group.want(t, firstID, "failed: 0 completed, 0 failed, 0 ended: "+
				"the CSMS did not accept BootNotification")
		})
}

func stepOf(t *testing.T, text string) script.Step {
	t.Helper()

	step, err := script.ParseStep(text)
	if err != nil {
		t.Fatal(err)
	}

	return step
}

func TestDo_scriptGoesOn(t *testing.T) {
	t.Parallel()

	runFleet(t, testPlan(t, charge, normal), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)
			group.do(t, unplug, firstID)
			after(time.Hour)

			group.want(t, firstID, oneDone)

			// The unplug of the script finds no car.
			group.wantActions(t, firstID, "plug-in, token EC000001, unplug")

			log := fmt.Sprint(texts(group.Status().Log))
			if log != "[cp001 by hand: unplug cp001 skipped: unplug]" {
				t.Errorf("log = %s", log)
			}
		})
}

func texts(log []fleet.Entry) []string {
	lines := make([]string, len(log))

	for index, entry := range log {
		lines[index] = entry.StationID + " " + entry.Text
	}

	return lines
}

func TestDo_rebootEndsTheSession(t *testing.T) {
	t.Parallel()

	runFleet(t, testPlan(t, charge, twoTimes), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)

			// Only the first station is up.
			group.do(t, reboot)
			after(time.Hour)

			group.want(t, firstID, "done: 1 completed, 0 failed, 1 ended")
			group.want(t, secondID, bothDone)
		})
}

func TestDo_wrongActionOrStation(t *testing.T) {
	t.Parallel()

	runFleet(t, testPlan(t, "", never), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Hour)

			err := group.Do(t.Context(), stepOf(t, "wait 1s"))
			if !errors.Is(err, fleet.ErrInvalidAction) {
				t.Errorf("wait: %v", err)
			}

			err = group.Do(t.Context(), stepOf(t, unplug), "cp999")
			if !errors.Is(err, fleet.ErrNoStation) {
				t.Errorf("unknown station: %v", err)
			}
		})
}

func TestDo_skipsWhatNeedsACar(t *testing.T) {
	t.Parallel()

	runFleet(t, testPlan(t, "", never), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Hour)
			group.want(t, firstID, "idle: 0 completed, 0 failed, 0 ended")

			for _, action := range []string{
				pause, "demand 6 1", plugIn, plugIn, "demand 10 1",
				pause, resume, "car-fault", unplug, unplug,
			} {
				group.do(t, action, firstID)
			}

			group.wantActions(t, firstID,
				"demand 6, plug-in, demand 10, pause, resume, car-fault, "+
					"unplug")
		})
}
