// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/evcorehq/virtual-evse/vevseapi"
	"go.yaml.in/yaml/v3"
)

var (
	errShare  = errors.New(`write the share as "40%"`)
	errNoCars = errors.New("no cars")
)

// carEntry is a car of the cars file (ADR 0019).
type carEntry struct {
	Name  string `yaml:"name"`
	Share string `yaml:"share"`
	// Script is a list of steps, or the path of a script file.
	Script yaml.Node `yaml:"script"`
}

// readCars returns the cars of --cars, or none.
func (p *planFlags) readCars() ([]*vevseapi.Car, error) {
	if p.cars == "" {
		return nil, nil
	}

	data, err := p.readFile(p.cars)
	if err != nil {
		return nil, err
	}

	entries, err := parseCars(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errUsage, p.cars, err)
	}

	cars := make([]*vevseapi.Car, len(entries))

	for index, entry := range entries {
		cars[index], err = p.carOf(entry)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: car %q: %w", errUsage, p.cars,
				entry.Name, err)
		}
	}

	return cars, nil
}

// parseCars reads a list of cars. An empty file has none, which is an error.
func parseCars(data []byte) ([]carEntry, error) {
	var entries []carEntry

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	err := decoder.Decode(&entries)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err //nolint:wrapcheck // the caller does
	}

	if len(entries) == noEnd {
		return nil, errNoCars
	}

	return entries, nil
}

func (p *planFlags) carOf(entry carEntry) (*vevseapi.Car, error) {
	digits, isPercent := strings.CutSuffix(entry.Share, "%")

	share, err := strconv.ParseInt(digits, decimal, shareBits)
	if err != nil || !isPercent {
		return nil, errShare
	}

	text, err := p.carScript(&entry.Script)
	if err != nil {
		return nil, err
	}

	return &vevseapi.Car{
		Name: entry.Name, SharePercent: int32(share), Script: text,
	}, nil
}

// carScript returns the script of a car. A path starts at the folder of the
// cars file.
func (p *planFlags) carScript(value *yaml.Node) (string, error) {
	value = meant(value)

	if value.Kind == yaml.ScalarNode {
		return p.readChecked(beside(p.cars, value.Value), checkScript)
	}

	var steps []string

	err := value.Decode(&steps)
	if err != nil {
		return "", fmt.Errorf(wrapValue, errValue, err)
	}

	text := strings.Join(steps, "\n") + "\n"

	return text, checkScript(strings.NewReader(text))
}

const (
	decimal   = 10
	shareBits = 32
)
