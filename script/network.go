// SPDX-License-Identifier: MIT

package script

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/evcorehq/virtual-evse/fault"
	"github.com/evcorehq/virtual-evse/station"
)

// The problems of [NetworkDegrade].
const (
	delayOf      = "delay"
	rateOf       = "rate"
	breakEveryOf = "break-every"
	silent       = "silent"
	equals       = "="
)

var errProblem = errors.New(
	"not delay=2s, rate=500, break-every=30s or silent")

func noProblem() station.Network {
	return station.Network{
		Delay: none, BytesPerSecond: none, BreakEvery: none, IsSilent: false,
	}
}

// Problems returns the arguments of [NetworkDegrade] for a bad network.
func Problems(network station.Network) []string {
	var words []string

	if network.Delay != none {
		words = append(words, delayOf+equals+network.Delay.String())
	}

	if network.BytesPerSecond != none {
		words = append(words,
			rateOf+equals+strconv.Itoa(network.BytesPerSecond))
	}

	if network.BreakEvery != none {
		words = append(words, breakEveryOf+equals+network.BreakEvery.String())
	}

	if network.IsSilent {
		words = append(words, silent)
	}

	return words
}

func readNetwork(step *Step, args []string) error {
	for _, arg := range args {
		err := readProblem(&step.Network, arg)
		if err != nil {
			return fmt.Errorf("%q is %w", arg, errProblem)
		}
	}

	return step.Network.Validate() //nolint:wrapcheck // the caller wraps
}

//nolint:wrapcheck // the caller does not show it
func readProblem(network *station.Network, arg string) error {
	name, value, hasValue := strings.Cut(arg, equals)

	var err error

	switch name {
	case delayOf:
		network.Delay, err = time.ParseDuration(value)
	case rateOf:
		network.BytesPerSecond, err = strconv.Atoi(value)
	case breakEveryOf:
		network.BreakEvery, err = time.ParseDuration(value)
	case silent:
		network.IsSilent = true

		if hasValue {
			return errProblem
		}
	default:
		return errProblem
	}

	return err
}

func readFault(step *Step, args []string) error {
	step.Fault = fault.Fault(args[first])

	return step.Fault.Validate() //nolint:wrapcheck // the caller wraps
}
