// SPDX-License-Identifier: MIT

package fleet

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/virtual-evse/profile"
)

var (
	errNoAnswer   = errors.New("no answer")
	errNotAllowed = errors.New("refused")
	errNotRaised  = errors.New("the station did not come back with security " +
		"profile 3")
)

const (
	// stageLimit bounds the wait for the answers to one command.
	stageLimit = time.Minute
	// raiseLimit bounds the wait for the connection with profile 3.
	raiseLimit = 2 * time.Minute
	// awayLimit bounds the wait for a station that the CSMS cannot reach.
	awayLimit = 30 * time.Second
	// askEvery is the time between two requests to the operator.
	askEvery = 2 * time.Second

	// raisedSlot is the configuration slot of the connection with security
	// profile 3. EVerest starts with slot 1.
	raisedSlot = 2
	// messageTimeoutS is the one of the connection that the station starts
	// with (package render).
	messageTimeoutS = 30

	accepted    = "Accepted"
	wrapEnrol   = "enrol: %s: %w"
	stepSign    = "sign the certificate"
	stepRaise   = "raise the security profile"
	stepConnect = "connect with security profile 3"
	stepEnrol   = "register the station"

	signCertificate   = "SignCertificate"
	certificateSigned = "CertificateSigned"
)

// Enrolment lets the CSMS sign the certificate of each station, in place of a
// [StationCA] (ADR 0026). A station starts with security profile 2 and a
// password of its own. Then the CSMS asks it for a certificate request, signs
// it, and moves the station to profile 3 (use cases A02 and A05).
type Enrolment struct {
	// CSMSURL is the address for security profile 2, when it is not the one
	// of the profile. A station of OCPP 1.6 cannot change its address.
	CSMSURL string
}

// Operator does what the operator of a CSMS does by hand.
type Operator interface {
	// Register makes the station of the profile known to the CSMS, and
	// returns its password: the one of the profile, or one that the CSMS made.
	Register(ctx context.Context, prof profile.Profile) (string, error)
	// Command makes the CSMS send a request to the station.
	Command(ctx context.Context, prof profile.Profile, action string,
		payload any) error
}

// checkEnrolment checks what the certificates of the CSMS need.
func (p Plan) checkEnrolment(last Identity) error {
	if p.Enrolment == nil {
		return nil
	}

	moves := p.Enrolment.CSMSURL != ""

	switch {
	case p.StationCA != nil:
		return invalid("a fleet has a station CA or an enrolment, not both")
	case p.Profile.SecurityProfile != profile.SecurityProfileMTLS:
		return invalid("an enrolment needs security profile 3, not %d",
			p.Profile.SecurityProfile)
	case p.Profile.OrganizationName == "":
		return invalid("an enrolment needs the OrganizationName and the " +
			"CountryName of the profile")
	case p.Profile.CSMSRootCA == "":
		return invalid("an enrolment needs the CSMSRootCA of the profile: a " +
			"station checks its certificate against it")
	case p.ProfileOf(last).SerialNumber() != last.StationID:
		return invalid("%q is too long for the serial number in a "+
			"certificate", last.StationID)
	case moves && p.speaks(profile.OCPP16):
		return invalid("a station of OCPP 1.6 cannot change its address, so " +
			"its enrolment has no address of its own")
	default:
		return nil
	}
}

// stage is one request of the CSMS, and the answers that must follow.
type stage struct {
	step    string
	action  string
	payload any
	answers []string // the actions
}

type object = map[string]any

// The parts of an answer that the enrolment reads.
type (
	statusAnswer struct {
		Status  string           `json:"status"`
		Results []variableResult `json:"setVariableResult"`
	}
	profileAnswer struct {
		Keys    []keyValue       `json:"configurationKey"`
		Results []variableResult `json:"getVariableResult"`
	}
	variableResult struct {
		Status string `json:"attributeStatus"`
		Value  string `json:"attributeValue"`
	}
	keyValue struct {
		Value string `json:"value"`
	}
)

// stagesOf returns what the CSMS sends to a station. csmsURL is the address
// for security profile 3.
func stagesOf(version profile.Version, csmsURL string) []stage {
	if version == profile.OCPP16 {
		return []stage{
			signing("ExtendedTriggerMessage", "SignChargePointCertificate"),
			raising("ChangeConfiguration", object{
				"key": "SecurityProfile", "value": "3",
			}),
		}
	}

	priority := variableOf("OCPPCommCtrlr", "NetworkConfigurationPriority")
	priority["attributeValue"] = "2,1"

	return []stage{
		signing("TriggerMessage", "SignChargingStationCertificate"),
		raising("SetNetworkProfile", object{
			"configurationSlot": raisedSlot,
			"connectionData": object{
				"messageTimeout": messageTimeoutS,
				"ocppCsmsUrl":    csmsURL,
				"ocppInterface":  "Wired0",
				"ocppTransport":  "JSON",
				// The value for 2.0.1 (Part 2, OCPPVersionEnumType). A
				// station of 2.1 ignores it, and a CSMS can refuse "OCPP21".
				"ocppVersion":     "OCPP20",
				"securityProfile": profile.SecurityProfileMTLS,
			},
		}),
		raising("SetVariables", object{"setVariableData": []object{priority}}),
		raising("Reset", object{"type": "Immediate"}),
	}
}

func signing(trigger, message string) stage {
	return stage{
		step: stepSign, action: trigger,
		payload: object{"requestedMessage": message},
		answers: []string{trigger, signCertificate, certificateSigned},
	}
}

func raising(action string, payload any) stage {
	return stage{
		step: stepRaise, action: action, payload: payload,
		answers: []string{action},
	}
}

// register makes the station known to the CSMS. The profile it returns has the
// password that the CSMS took.
func (c *charger) register(
	ctx context.Context, prof profile.Profile,
) (profile.Profile, error) {
	if c.plan.Enrolment == nil {
		return prof, nil
	}

	c.update(func(s *StationStatus) { s.Step = stepEnrol })

	password, err := c.operator.Register(ctx, prof)
	if err == nil {
		prof.BasicAuthPassword = password
		err = prof.Validate()
	}

	if err != nil {
		return prof, fmt.Errorf(wrapEnrol, stepEnrol, err)
	}

	return prof, nil
}

// enrol gets the station a certificate of the CSMS and moves it to security
// profile 3.
func (c *charger) enrol(ctx context.Context) error {
	if c.plan.Enrolment == nil {
		return nil
	}

	target := c.plan.targetOf(c.identity)

	for _, next := range stagesOf(target.OCPPVersion, target.CSMSURL) {
		c.update(func(s *StationStatus) { s.Step = next.step })

		err := c.pass(ctx, next)
		if err != nil {
			return fmt.Errorf(wrapEnrol, next.step,
				cmp.Or(context.Cause(ctx), err))
		}
	}

	c.update(func(s *StationStatus) { s.Step = stepConnect })

	err := c.awaitRaised(ctx)
	if err != nil {
		return fmt.Errorf(wrapEnrol, stepConnect,
			cmp.Or(context.Cause(ctx), err))
	}

	c.note("enrolled: security profile 3")

	return nil
}

// pass sends the request of a stage and waits for its answers.
func (c *charger) pass(ctx context.Context, next stage) error {
	ctx, cancel := context.WithTimeout(ctx, stageLimit)
	defer cancel()

	c.ledger.forget(next.answers...)

	err := c.command(ctx, next)
	if err != nil {
		return err
	}

	for _, action := range next.answers {
		content, err := c.ledger.awaitAnswer(ctx, action)
		if err != nil {
			return err
		}

		if !isAccepted(content) {
			return fmt.Errorf("%s: %w: %s", action, errNotAllowed, content)
		}
	}

	return nil
}

// command sends the request of a stage. It tries again for a while, because a
// station can be away: EVerest boots twice when the CSMS triggers a
// BootNotification at once (docs/upstream.md).
func (c *charger) command(ctx context.Context, next stage) error {
	away, cancel := context.WithTimeout(ctx, awayLimit)
	defer cancel()

	for {
		err := c.operator.Command(ctx, c.profile, next.action, next.payload)
		if err == nil || !pause(away, askEvery) {
			return err //nolint:wrapcheck // it names the adapter
		}
	}
}

// isAccepted reads the status of an answer. The one of SetVariables is in its
// only result. RebootRequired is as good there: a Reset follows.
func isAccepted(content string) bool {
	var answer statusAnswer

	err := json.Unmarshal([]byte(content), &answer)
	if err != nil {
		return false // a CALLERROR
	}

	if len(answer.Results) == none {
		return answer.Status == accepted
	}

	status := answer.Results[none].Status

	return status == accepted || status == "RebootRequired"
}

// awaitRaised makes the CSMS ask the station for its security profile until it
// is 3. The CSMS cannot ask while the station is away. A station that cannot
// connect with profile 3 comes back with profile 2.
func (c *charger) awaitRaised(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, raiseLimit)
	defer cancel()

	question, payload := questionOf(c.profile.OCPPVersion)

	c.ledger.forget(question)

	var last error

	for pause(ctx, askEvery) {
		last = c.operator.Command(ctx, c.profile, question, payload)
		if last != nil {
			continue
		}

		var content string

		content, last = c.awaitProfile(ctx, question)
		if last == nil && securityProfileIn(content) == "3" {
			return nil
		}
	}

	if last != nil {
		return fmt.Errorf("%w: %w", errNotRaised, last)
	}

	return errNotRaised
}

// awaitProfile waits a moment for an answer, because the connection can end
// between the question and the answer. A later answer counts for the next
// question.
func (c *charger) awaitProfile(
	ctx context.Context, question string,
) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, askEvery)
	defer cancel()

	content, err := c.ledger.awaitAnswer(ctx, question)
	if err == nil {
		c.ledger.forget(question)
	}

	return content, err
}

func questionOf(version profile.Version) (string, object) {
	const variable = "SecurityProfile"

	if version == profile.OCPP16 {
		return "GetConfiguration", object{"key": []string{variable}}
	}

	return "GetVariables", object{
		"getVariableData": []object{variableOf("SecurityCtrlr", variable)},
	}
}

// variableOf names a variable of the device model.
func variableOf(component, variable string) object {
	named := func(name string) object { return object{"name": name} }

	return object{"component": named(component), "variable": named(variable)}
}

// securityProfileIn reads the answer to questionOf.
func securityProfileIn(content string) string {
	var answer profileAnswer

	err := json.Unmarshal([]byte(content), &answer)
	if err != nil {
		return ""
	}

	switch {
	case len(answer.Keys) > none:
		return answer.Keys[none].Value
	case len(answer.Results) > none:
		return answer.Results[none].Value
	default:
		return ""
	}
}

// newPassword returns a password for one station. OCPP 1.6 allows 16 to 20
// bytes.
func newPassword() string {
	const longest = 20

	return rand.Text()[:longest]
}
