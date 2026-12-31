// SPDX-License-Identifier: MIT

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.yaml.in/yaml/v3"
)

const (
	flagConfig = "config"
	flagScript = "script"
	flagRandom = "random"
	flagCars   = "cars"
	wrapValue  = "%w: %w"
	// comma stands between the parts of an option.
	comma = ","
)

var (
	errOption = errors.New("unknown option")
	errValue  = errors.New("wrong kind of value")
)

// loadConfig takes the options of the --config file (ADR 0018). A flag of
// the command line wins over the file.
func (p *planFlags) loadConfig(cmd *cobra.Command, _ []string) error {
	if p.config == "" {
		return nil
	}

	values, err := readConfig(p.config)
	if err != nil {
		return fmt.Errorf("%w: %s: %w", errUsage, p.config, err)
	}

	// A script and cars exclude each other, so one of them on the command
	// line wins over both.
	if cmd.Flags().Changed(flagScript) || cmd.Flags().Changed(flagCars) {
		delete(values, flagScript)
		delete(values, flagCars)
	}

	for name, value := range values {
		err = p.setFlag(cmd.Flags().Lookup(name), &value, cmd.Flags())
		if err != nil {
			return fmt.Errorf("%w: %s: %s: %w", errUsage, p.config, name,
				err)
		}
	}

	return nil
}

// readConfig returns the values of a config file by option. Its options are
// the flags of fleet run. fleet list takes the same file, and skips what it
// has no use for.
func readConfig(path string) (map[string]yaml.Node, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the user's own file
	if err != nil {
		return nil, err //nolint:wrapcheck // the caller does
	}

	var values map[string]yaml.Node

	err = yaml.Unmarshal(data, &values)
	if err != nil {
		return nil, err //nolint:wrapcheck // the caller does
	}

	known := &cobra.Command{}
	new(planFlags).all(known, noEnd)

	for name := range values {
		if name == flagConfig || known.Flags().Lookup(name) == nil {
			return nil, fmt.Errorf("%w: %q", errOption, name)
		}
	}

	return values, nil
}

// setFlag gives a flag its value of the file. A nil flag is one that the
// command does not have.
func (p *planFlags) setFlag(
	flag *pflag.Flag, value *yaml.Node, flags *pflag.FlagSet,
) error {
	if flag == nil || flag.Changed {
		return nil
	}

	text, err := p.flagText(flag.Name, value)
	if err != nil {
		return err
	}

	return flags.Set(flag.Name, text) //nolint:wrapcheck // the caller does
}

// flagText returns a value of the file as the command line has it.
func (p *planFlags) flagText(name string, value *yaml.Node) (string, error) {
	value = meant(value)

	switch value.Kind { //nolint:exhaustive // the others are wrong
	case yaml.ScalarNode:
		if name == flagProfile || name == flagCars || isLines(name) ||
			isPEM(name) {
			return beside(p.config, value.Value), nil
		}

		return value.Value, nil
	case yaml.SequenceNode:
		return p.listText(name, value)
	case yaml.MappingNode:
		return p.mapText(name, value)
	default:
		return "", errValue
	}
}

// meant returns the value that a YAML alias stands for, or the value itself.
func meant(value *yaml.Node) *yaml.Node {
	if value.Kind == yaml.AliasNode {
		return value.Alias
	}

	return value
}

// withoutAliases returns a copy of value with the values that its aliases
// stand for.
func withoutAliases(value *yaml.Node) *yaml.Node {
	plain := *meant(value)
	plain.Anchor = ""
	plain.Content = make([]*yaml.Node, len(plain.Content))

	for index, part := range meant(value).Content {
		plain.Content[index] = withoutAliases(part)
	}

	return &plain
}

// isLines says whether the option is a file whose lines can stand in the
// config file.
func isLines(name string) bool {
	return name == flagScript || name == flagRandom
}

func (p *planFlags) listText(name string, value *yaml.Node) (string, error) {
	if name == flagCars {
		var probe any

		err := value.Decode(&probe) // it refuses an alias of itself
		if err != nil {
			return "", fmt.Errorf(wrapValue, errValue, err)
		}

		// The anchor of an alias can be outside the cars.
		data, err := yaml.Marshal(withoutAliases(value))
		if err != nil {
			return "", fmt.Errorf(wrapValue, errValue, err)
		}

		return p.keep(name, string(data)), nil
	}

	var items []string

	err := value.Decode(&items)
	if err != nil {
		return "", fmt.Errorf(wrapValue, errValue, err)
	}

	if isLines(name) {
		return p.keep(name, strings.Join(items, "\n")+"\n"), nil
	}

	return strings.Join(items, comma), nil
}

func (p *planFlags) mapText(name string, value *yaml.Node) (string, error) {
	switch name {
	case flagProfile:
		return p.keepProfile(value)
	case flagCSMS:
		return pairs(value)
	default:
		return "", errValue
	}
}

// beside returns a path that stands in a file, and starts at its folder.
func beside(file, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}

	return filepath.Join(filepath.Dir(file), path)
}

// keep holds a text that is in the file itself, and returns the name that
// stands for its path.
func (p *planFlags) keep(name, text string) string {
	place := p.config + "#" + name

	if p.inside == nil {
		p.inside = map[string]string{}
	}

	p.inside[place] = text

	return place
}

// keepProfile holds a profile that is in the file itself. The values go on
// as text, which the JSON form of the API takes for every field. So 1.6 is
// a version and no number.
func (p *planFlags) keepProfile(value *yaml.Node) (string, error) {
	var fields map[string]string

	err := value.Decode(&fields)
	if err != nil {
		return "", fmt.Errorf(wrapValue, errValue, err)
	}

	data, err := json.Marshal(fields)
	if err != nil {
		return "", fmt.Errorf(wrapValue, errValue, err)
	}

	return p.keep(flagProfile, string(data)), nil
}

// readFile returns the content of a file, or of its part of the config.
func (p *planFlags) readFile(path string) ([]byte, error) {
	if text, ok := p.inside[path]; ok {
		return []byte(text), nil
	}

	data, err := os.ReadFile(path) //nolint:gosec // the user's own file
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUsage, err)
	}

	return data, nil
}

// pairs returns a mapping as KEY=VALUE, separated by commas. So no part can
// have a comma.
func pairs(value *yaml.Node) (string, error) {
	var fields map[string]string

	err := value.Decode(&fields)
	if err != nil {
		return "", fmt.Errorf(wrapValue, errValue, err)
	}

	list := make([]string, noEnd, len(fields))

	for _, key := range slices.Sorted(maps.Keys(fields)) {
		pair := key + "=" + fields[key]
		if strings.Contains(pair, comma) {
			return "", fmt.Errorf("%w: %s has a comma", errValue, pair)
		}

		list = append(list, pair)
	}

	return strings.Join(list, comma), nil
}
