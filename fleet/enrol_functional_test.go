//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package fleet_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/internal/testcert"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/station"
)

const (
	consent      = `{"status":"Accepted"}`
	refusal      = `{"status":"Rejected"}`
	enrolTime    = 5 * time.Minute
	trigger      = "TriggerMessage"
	getVariables = "GetVariables"
	question     = "Get" // GetConfiguration or GetVariables
	signing      = "SignCertificate"
	setVariables = "SetVariables"
	signed       = "CertificateSigned"
	mtlsURL      = "wss://csms:8444/"
	tlsURL       = "wss://csms:8443/"
	// slowAnswer is longer than the wait for an answer.
	slowAnswer = 3 * time.Second
)

var errAway = errors.New("station offline")

// desk is an operator whose CSMS reaches the fake stations at once.
type desk struct {
	bench    *bench
	password string            // that the CSMS makes, or empty
	noDesk   error             // the error of Register
	answers  map[string]string // by action, in place of the friendly ones
	away     map[string]int    // how many requests find no station, by name
	slow     time.Duration     // how long an answer to a question takes
	breaks   string            // the action that stops the station

	mu       sync.Mutex
	commands []string
	payloads map[string]string
}

func newDesk(group *bench) *desk {
	return &desk{
		bench: group, password: "", noDesk: nil,
		answers: map[string]string{},
		away:    map[string]int{trigger: once, question: once},
		slow:    never, breaks: "",
		mu: sync.Mutex{}, commands: nil, payloads: map[string]string{},
	}
}

func (d *desk) Register(
	_ context.Context, prof profile.Profile,
) (string, error) {
	if d.password != "" || d.noDesk != nil {
		return d.password, d.noDesk
	}

	return prof.BasicAuthPassword, nil
}

func (d *desk) Command(
	_ context.Context, prof profile.Profile, action string, payload any,
) error {
	text, err := json.Marshal(payload)
	if err != nil {
		return err //nolint:wrapcheck // a fake
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.isAway(action) {
		return errAway
	}

	d.payloads[action] = string(text)

	if prof.StationID == firstID && !strings.HasPrefix(action, "Get") {
		d.commands = append(d.commands, action)
	}

	fake := d.bench.fake(prof.StationID)
	if action == d.breaks {
		fake.stop()
	}

	d.deliver(fake, action, string(text))

	return nil
}

// deliver hands the request to the station.
func (d *desk) deliver(fake *fakeStation, action, request string) {
	answer := d.answerTo(action)

	if strings.HasPrefix(action, question) {
		time.AfterFunc(d.slow, func() { fake.receive(action, request, answer) })

		return
	}

	fake.receive(action, request, answer)

	if strings.HasSuffix(action, trigger) {
		d.sign(fake, answer)
	}
}

// isAway counts a request that finds no station.
func (d *desk) isAway(action string) bool {
	for name, count := range d.away {
		if strings.Contains(action, name) && count > never {
			d.away[name]--

			return true
		}
	}

	return false
}

// sign gives a station that took the trigger its certificate.
func (d *desk) sign(fake *fakeStation, taken string) {
	if taken != consent {
		return
	}

	fake.mu.Lock()
	fake.call(signing, `{"csr":"x"}`, d.answerTo(signing))
	fake.mu.Unlock()

	if d.answerTo(signing) == consent {
		fake.receive(signed, `{"certificateChain":"x"}`, d.answerTo(signed))
	}
}

func (d *desk) answerTo(action string) string {
	if answer, ok := d.answers[action]; ok {
		return answer
	}

	switch action {
	case setVariables:
		return `{"setVariableResult":[{"attributeStatus":"Accepted"}]}`
	case getVariables:
		return `{"getVariableResult":[{"attributeValue":"3"}]}`
	case "GetConfiguration":
		return `{"configurationKey":[{"key":"SecurityProfile","value":"3"}]}`
	default:
		return consent
	}
}

// receive logs a request of the CSMS and the answer of the station.
func (f *fakeStation) receive(action, request, answer string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.closed {
		return
	}

	f.sent++
	uniqueID := fmt.Sprintf("csms-%d", f.sent)

	for _, msg := range []station.Message{
		{Time: time.Now(), Sent: false, Text: fmt.Sprintf(
			`[2,"%s","%s",%s]`, uniqueID, action, request)},
		{Time: time.Now(), Sent: true, Text: fmt.Sprintf(`[3,"%s",%s]`,
			uniqueID, answer)},
	} {
		f.messages <- msg
	}
}

func enrolPlan(t *testing.T, version profile.Version) fleet.Plan {
	t.Helper()

	plan := testPlan(t, charge, once)
	plan.Profile.OCPPVersion = version
	plan.Profile.SecurityProfile = profile.SecurityProfileMTLS
	plan.Profile.CSMSURL = mtlsURL
	plan.Profile.CSMSRootCA = testcert.New(t, testcert.Plain).Certificate
	plan.Profile.OrganizationName = owner
	plan.Profile.CountryName = "ES"
	plan.Enrolment = &fleet.Enrolment{CSMSURL: ""}

	return plan
}

func TestFleet_enrols(t *testing.T) {
	t.Parallel()

	for version, want := range map[profile.Version]string{
		profile.OCPP16: "ExtendedTriggerMessage, ChangeConfiguration",
		profile.OCPP201: "TriggerMessage, SetNetworkProfile, SetVariables, " +
			"Reset",
		profile.OCPP21: "TriggerMessage, SetNetworkProfile, SetVariables, " +
			"Reset",
	} {
		group := newBench(friendly(), nil)
		operator := newDesk(group)
		group.operator = operator

		runBench(t, enrolPlan(t, version), group,
			func(t *testing.T, group *bench) {
				t.Helper()
				time.Sleep(time.Hour)
				synctest.Wait()

				group.want(t, firstID, oneDone)
				group.want(t, secondID, oneDone)
			})

		if got := strings.Join(operator.commands, comma); got != want {
			t.Errorf("%s: got %s, want %s", version, got, want)
		}

		checkStart(t, group)
	}
}

// checkStart checks what the stations of an enrolment start with.
func checkStart(t *testing.T, group *bench) {
	t.Helper()

	one, other := group.profiles[firstID], group.profiles[secondID]
	if one.SecurityProfile != profile.SecurityProfileTLS {
		t.Errorf("starts with security profile %d", one.SecurityProfile)
	}

	if one.BasicAuthPassword == other.BasicAuthPassword {
		t.Error("two stations share a password")
	}
}

// Each answer comes after the wait for it, and before the next question.
func TestFleet_enrolsWithSlowAnswers(t *testing.T) {
	t.Parallel()

	group := newBench(friendly(), nil)
	operator := newDesk(group)
	operator.slow = slowAnswer
	group.operator = operator

	runBench(t, enrolPlan(t, profile.OCPP21), group,
		func(t *testing.T, group *bench) {
			t.Helper()
			time.Sleep(time.Hour)
			synctest.Wait()
			group.want(t, firstID, oneDone)
		})
}

// CitrineOS has a port for each security profile.
func TestFleet_enrolsAtAnotherAddress(t *testing.T) {
	t.Parallel()

	group := newBench(friendly(), nil)
	operator := newDesk(group)
	operator.password = "made-by-the-csms"
	group.operator = operator

	plan := enrolPlan(t, profile.OCPP201)
	plan.Enrolment.CSMSURL = tlsURL

	runBench(t, plan, group, func(t *testing.T, group *bench) {
		t.Helper()
		time.Sleep(time.Hour)
		synctest.Wait()
		group.want(t, firstID, oneDone)
	})

	started := group.profiles[firstID]
	if started.CSMSURL != tlsURL ||
		started.BasicAuthPassword != operator.password {
		t.Errorf("started at %s with %s", started.CSMSURL,
			started.BasicAuthPassword)
	}

	raised := operator.payloads["SetNetworkProfile"]
	for _, want := range []string{
		mtlsURL, `"ocppVersion":"OCPP20"`, `"securityProfile":3`,
		`"configurationSlot":2`,
	} {
		if !strings.Contains(raised, want) {
			t.Errorf("SetNetworkProfile is %s, without %s", raised, want)
		}
	}

	first := operator.payloads[setVariables]
	if !strings.Contains(first, `"attributeValue":"2,1"`) ||
		!strings.Contains(first, "NetworkConfigurationPriority") {
		t.Errorf("SetVariables is %s", first)
	}
}

// The error names the step, and what the CSMS or the station answered.
func TestFleet_enrolFails(t *testing.T) { //nolint:funlen // a table
	t.Parallel()

	const failed = "failed: 0 completed, 0 failed, 0 ended: enrol: "

	for name, test := range map[string]struct {
		version profile.Version
		change  func(d *desk)
		want    string
	}{
		"adapter": {
			profile.OCPP16, func(d *desk) { d.noDesk = errAway },
			"register the station: station offline",
		},
		"password": {
			profile.OCPP16, func(d *desk) { d.password = "short" },
			"register the station: invalid station profile: " +
				"BasicAuthPassword: ",
		},
		"trigger": {
			profile.OCPP21, func(d *desk) { d.answers[trigger] = refusal },
			"sign the certificate: TriggerMessage: refused: " + refusal,
		},
		"no station": {
			profile.OCPP21, func(d *desk) { d.away[trigger] = queue },
			"sign the certificate: station offline",
		},
		"signer": {
			profile.OCPP16, func(d *desk) { d.answers[signing] = refusal },
			"sign the certificate: SignCertificate: refused: " + refusal,
		},
		"certificate": {
			profile.OCPP16, func(d *desk) { d.answers[signed] = refusal },
			"sign the certificate: CertificateSigned: refused: " + refusal,
		},
		"priority": {
			profile.OCPP21, func(d *desk) {
				d.answers[setVariables] = `{"setVariableResult":` +
					`[{"attributeStatus":"Rejected"}]}`
			},
			"raise the security profile: SetVariables: refused: ",
		},
		"not raised": {
			profile.OCPP16, func(d *desk) {
				d.answers["GetConfiguration"] = `{"configurationKey":` +
					`[{"key":"SecurityProfile","value":"2"}]}`
			},
			"connect with security profile 3: the station did not come back",
		},
		"gone": {
			profile.OCPP21, func(d *desk) { d.away[question] = queue },
			"connect with security profile 3: the station did not come " +
				"back with security profile 3: station offline",
		},
	} {
		group := newBench(friendly(), nil)
		operator := newDesk(group)
		test.change(operator)
		group.operator = operator

		runBench(t, enrolPlan(t, test.version), group,
			func(t *testing.T, group *bench) {
				t.Helper()
				time.Sleep(enrolTime)
				synctest.Wait()

				got := group.station(t, firstID)
				text := fmt.Sprintf("%s: %d completed, %d failed, %d ended: %s",
					got.State, got.Completed, got.Failed, got.Ended, got.Error)

				if !strings.HasPrefix(text, failed+test.want) {
					t.Errorf("%s: got %s\nwant %s", name, text,
						failed+test.want)
				}
			})
	}
}

// The error is the stop of the station, and not an answer that is missing.
func TestFleet_enrolStopped(t *testing.T) {
	t.Parallel()

	for action, step := range map[string]string{
		trigger:      "sign the certificate",
		getVariables: "connect with security profile 3",
	} {
		group := newBench(friendly(), nil)
		operator := newDesk(group)
		operator.breaks = action
		group.operator = operator

		runBench(t, enrolPlan(t, profile.OCPP21), group,
			func(t *testing.T, group *bench) {
				t.Helper()
				time.Sleep(enrolTime)
				synctest.Wait()

				want := "enrol: " + step + ": the station stopped"
				if got := group.station(t, firstID).Error; got != want {
					t.Errorf("got %q, want %q", got, want)
				}
			})
	}
}

func TestPlan_wrongEnrolment(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(p *fleet.Plan){
		"profile 2": func(p *fleet.Plan) {
			p.Profile.SecurityProfile = profile.SecurityProfileTLS
		},
		"no organization": func(p *fleet.Plan) {
			p.Profile.OrganizationName, p.Profile.CountryName = "", ""
		},
		"no root": func(p *fleet.Plan) { p.Profile.CSMSRootCA = "" },
		"long identity": func(p *fleet.Plan) {
			p.Profile.StationID = strings.Repeat("a", len(signed)+len(signing))
		},
		"another address with 1.6": func(p *fleet.Plan) {
			p.Enrolment.CSMSURL = tlsURL
		},
		"ws": func(p *fleet.Plan) { p.Profile.CSMSURL = plainURL },
		"station CA": func(p *fleet.Plan) {
			p.StationCA = securePlan(t,
				testcert.New(t, testcert.Plain)).StationCA
		},
	} {
		plan := enrolPlan(t, profile.OCPP16)
		change(&plan)

		err := plan.Validate()
		if !errors.Is(err, fleet.ErrInvalidPlan) {
			t.Errorf("%s: got %v, want ErrInvalidPlan", name, err)
		}
	}

	moved := enrolPlan(t, profile.OCPP21)
	moved.Enrolment.CSMSURL, moved.Profile.CSMSURL = tlsURL, plainURL

	err := moved.Validate()
	if !errors.Is(err, fleet.ErrInvalidPlan) {
		t.Errorf("ws for profile 3: got %v, want ErrInvalidPlan", err)
	}

	//nolint:exhaustruct_v5 // the operator is missing
	_, err = fleet.New(fleet.Config{Plan: enrolPlan(t, profile.OCPP16)})
	if !errors.Is(err, fleet.ErrInvalidPlan) {
		t.Errorf("no operator: got %v, want ErrInvalidPlan", err)
	}
}
