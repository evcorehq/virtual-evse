// SPDX-License-Identifier: MIT

// Package script reads and runs the scripts of vevse run (ADR 0013, ADR
// 0015): what a driver and a car do at one charging station, one action per
// line.
//
//	# A comment. Empty lines are fine.
//	plug-in
//	wait 30s
//	token
//	wait-for ChargingStarted 60s
//	wait 9m
//	unplug
//
// The actions:
//
//	plug-in            the car connects
//	unplug             the car leaves
//	token [ID [TYPE]]  the driver shows the card ID, or the station's own
//	demand AMPERE PHASES  the car draws this current on 1 or 3 phases
//	pause, resume      the car stops or goes on charging, still plugged in
//	car-fault          the car leaks current to earth, until it leaves
//	network-down       the station loses its connection to the CSMS
//	network-up         the station can reach the CSMS again
//	reboot             the station loses power and boots again
//	wait DURATION      waits; the speed shortens it
//	wait-for EVENT DURATION  waits for a session event, at most this long
//	                   in real time
//
// A script speaks of physical events only and holds no verdict on OCPP
// rules. Test cases belong in Octane (ADR 0008).
package script

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/station"
)

// ErrInvalid is the error that [Parse] and [ParseStep] wrap.
var ErrInvalid = errors.New("invalid script")

// Action is what one line of a script does.
type Action string

// The actions, as a script writes them.
const (
	PlugIn   Action = "plug-in"
	Unplug   Action = "unplug"
	Token    Action = "token"
	Demand   Action = "demand"
	Pause    Action = "pause"
	Resume   Action = "resume"
	CarFault Action = "car-fault"
	Reboot   Action = "reboot"
	Wait     Action = "wait"
	WaitFor  Action = "wait-for"
	// NetworkDown and NetworkUp need a station with a relay.
	NetworkDown Action = "network-down"
	NetworkUp   Action = "network-up"
)

// Step is one action with its arguments.
type Step struct {
	// Line is the line number in the script, from 1.
	Line int
	// Action says which of the fields below count.
	Action Action
	// Token is the card of [Token]. Empty means the station's own card.
	Token string
	// TokenType is the EVerest type of Token, such as "MacAddress". Empty
	// means "ISO14443", an RFID card.
	TokenType string
	// Demand is the argument of [Demand].
	Demand carsim.Demand
	// Event is what [WaitFor] waits for.
	Event station.EventName
	// Duration is the argument of [Wait], and the limit of [WaitFor].
	Duration time.Duration
}

// newStep returns a step without arguments.
func newStep(action Action) Step {
	return Step{
		Line: none, Action: action, Token: "", TokenType: "",
		Demand: carsim.Demand{CurrentA: none, Phases: none},
		Event:  "", Duration: none,
	}
}

// String returns the step as a script writes it.
func (s Step) String() string {
	words := []string{string(s.Action)}

	switch s.Action {
	case Token:
		if s.Token != "" {
			words = append(words, s.Token)
		}

		if s.TokenType != "" {
			words = append(words, s.TokenType)
		}
	case Demand:
		words = append(words, fmt.Sprint(s.Demand.CurrentA),
			strconv.Itoa(s.Demand.Phases))
	case Wait:
		words = append(words, s.Duration.String())
	case WaitFor:
		words = append(words, string(s.Event), s.Duration.String())
	case PlugIn, Unplug, Pause, Resume, CarFault, Reboot, NetworkDown,
		NetworkUp:
		fallthrough
	default: // no argument
	}

	return strings.Join(words, " ")
}

// Script is a list of steps that run in order.
type Script []Step

// comment starts a comment line.
const comment = "#"

// Parse reads a script. It checks every line: the error names the first
// wrong one. A script without a step is an error too.
func Parse(r io.Reader) (Script, error) {
	var steps Script

	lines := bufio.NewScanner(r)
	number := firstLine

	for ; lines.Scan(); number++ {
		words := strings.Fields(lines.Text())
		if isBlank(words) {
			continue
		}

		step, err := parseWords(words)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", number, err)
		}

		step.Line = number
		steps = append(steps, step)
	}

	err := lines.Err()
	if err != nil {
		return nil, fmt.Errorf("line %d: %w: %w", number, ErrInvalid, err)
	}

	if steps == nil {
		return nil, fmt.Errorf("%w: it has no action", ErrInvalid)
	}

	return steps, nil
}

const (
	none        = 0
	first       = 0
	second      = 1
	firstLine   = 1
	float64Bits = 64
	wrapInvalid = "%w: %w"
)

// isBlank reports whether a line is empty or a comment.
func isBlank(words []string) bool {
	return len(words) == none || strings.HasPrefix(words[first], comment)
}

// ParseStep reads one action with its arguments, such as "token AABBCCDD".
// The Line of the step is 0.
func ParseStep(text string) (Step, error) {
	words := strings.Fields(text)
	if isBlank(words) {
		return newStep(""), fmt.Errorf("%w: no action", ErrInvalid)
	}

	return parseWords(words)
}

// form says how an action is written: its usage, which also gives the
// number of its arguments, and the function that reads them.
type form struct {
	usage string
	read  func(step *Step, args []string) error
}

func forms() map[Action]form {
	return map[Action]form{
		PlugIn:      {string(PlugIn), nil},
		Unplug:      {string(Unplug), nil},
		Pause:       {string(Pause), nil},
		Resume:      {string(Resume), nil},
		CarFault:    {string(CarFault), nil},
		Reboot:      {string(Reboot), nil},
		NetworkDown: {string(NetworkDown), nil},
		NetworkUp:   {string(NetworkUp), nil},
		Token:       {"token [ID [TYPE]]", readToken},
		Demand:      {"demand AMPERE PHASES", readDemand},
		Wait:        {"wait DURATION", readWait},
		WaitFor:     {"wait-for EVENT DURATION", readWaitFor},
	}
}

// formOf returns how an action is written.
func formOf(action Action) (form, error) {
	found, known := forms()[action]

	if !known {
		return found, fmt.Errorf("%w: unknown action %q", ErrInvalid, action)
	}

	return found, nil
}

func parseWords(words []string) (Step, error) {
	args := words[second:]
	step := newStep(Action(words[first]))

	form, err := formOf(step.Action)
	if err != nil {
		return step, err
	}

	switch {
	case step.Action == Token && len(args) == none:
		return step, nil
	case step.Action == Token && len(args) == one: // TYPE is optional
	case len(args) != strings.Count(form.usage, " "):
		return step, fmt.Errorf("%w: write it as %q", ErrInvalid, form.usage)
	case form.read == nil:
		return step, nil
	default:
	}

	err = form.read(&step, args)
	if err != nil {
		return step, fmt.Errorf(wrapInvalid, ErrInvalid, err)
	}

	return step, nil
}

func readToken(step *Step, args []string) error {
	step.Token = args[first]
	if len(args) > one {
		step.TokenType = args[second]
	}

	//nolint:wrapcheck // the caller wraps
	return tokenOf(step.Token, step.TokenType).Validate()
}

// tokenOf returns a token. Without a type it is an RFID card.
func tokenOf(value, kind string) station.Token {
	return station.Token{
		Value: value, Type: cmp.Or(kind, station.TokenISO14443),
	}
}

func readDemand(step *Step, args []string) error {
	current, err := strconv.ParseFloat(args[first], float64Bits)
	if err != nil {
		return fmt.Errorf("%w: ampere", err)
	}

	phases, err := strconv.Atoi(args[second])
	if err != nil {
		return fmt.Errorf("%w: phases", err)
	}

	step.Demand = carsim.Demand{CurrentA: current, Phases: phases}

	return step.Demand.Validate() //nolint:wrapcheck // the caller wraps
}

func readWait(step *Step, args []string) error {
	return readDuration(step, args[first])
}

var (
	errEvent    = errors.New("unknown event")
	errDuration = errors.New("not a duration such as 30s or 9m")
)

func readWaitFor(step *Step, args []string) error {
	step.Event = station.EventName(args[first])
	if !step.Event.Valid() {
		return fmt.Errorf("%w %q", errEvent, step.Event)
	}

	return readDuration(step, args[second])
}

func readDuration(step *Step, text string) error {
	wait, err := time.ParseDuration(text)
	if err != nil || wait <= none {
		return fmt.Errorf("%q is %w", text, errDuration)
	}

	step.Duration = wait

	return nil
}
