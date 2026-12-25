// SPDX-License-Identifier: MIT

package render

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
)

// ErrDeviceModel is the error [ComponentConfig] wraps when the base has no
// component or variable of that name, or holds a file that is not a component.
var ErrDeviceModel = errors.New("render: the device model does not fit")

// The layout of EVerest's component config folder: one JSON file for each
// component. The components of the EVSEs are custom ones.
const (
	standardizedDir = "standardized"
	customDir       = "custom"
	baseEVSE        = customDir + "/EVSE_1.json"
	baseConnector   = customDir + "/Connector_1_1.json"
	onlyConnector   = 1
	fieldEVSE       = "evse_id"
	firstAttribute  = 0
	none            = 0
	wrapDeviceModel = "%w: %w"
)

// component is one component config file. It keeps the fields that render does
// not change.
type component map[string]any

// ComponentConfig returns the files of [ComponentConfigDir], by their path in
// it: the components of base with the values of a [DeviceModelFile], and one
// EVSE with one connector for each EVSE of the station.
//
// base is EVerest's own folder in its installation,
// share/everest/modules/OCPP201/component_config. libocpp reads a whole
// folder and cannot lay a second one over it.
func ComponentConfig(deviceModelFile []byte, base fs.FS) (Files, error) {
	var model deviceModel

	err := json.Unmarshal(deviceModelFile, &model)
	if err != nil {
		return nil, fmt.Errorf(wrapDeviceModel, ErrDeviceModel, err)
	}

	components, err := readComponents(base, model.EVSEs)
	if err != nil {
		return nil, err
	}

	err = setVariables(components, model.Variables)
	if err != nil {
		return nil, err
	}

	files := Files{}

	for name, one := range components {
		files[name], err = marshal(one)
		if err != nil {
			return nil, err
		}
	}

	return files, nil
}

// readComponents returns the components of a station, by their path.
func readComponents(base fs.FS, evses int) (map[string]component, error) {
	names, err := fs.Glob(base, standardizedDir+"/*.json")
	if err != nil {
		return nil, fmt.Errorf(wrapDeviceModel, ErrDeviceModel, err)
	}

	components := map[string]component{}

	for _, name := range names {
		components[name], err = readComponent(base, name)
		if err != nil {
			return nil, err
		}
	}

	for evse := firstEVSE; evse < firstEVSE+evses; evse++ {
		err = addEVSE(components, base, evse)
		if err != nil {
			return nil, err
		}
	}

	return components, nil
}

// addEVSE adds an EVSE and its connector, as copies of the first ones.
func addEVSE(components map[string]component, base fs.FS, evse int) error {
	for from, name := range map[string]string{
		baseEVSE: fmt.Sprintf("EVSE_%d.json", evse),
		baseConnector: fmt.Sprintf(
			"Connector_%d_%d.json", evse, onlyConnector),
	} {
		one, err := readComponent(base, from)
		if err != nil {
			return err
		}

		one[fieldEVSE] = evse
		components[path.Join(customDir, name)] = one
	}

	return nil
}

func readComponent(base fs.FS, name string) (component, error) {
	data, err := fs.ReadFile(base, name)
	if err != nil {
		return nil, fmt.Errorf(wrapDeviceModel, ErrDeviceModel, err)
	}

	var read component

	err = json.Unmarshal(data, &read)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrDeviceModel, name, err)
	}

	return read, nil
}

// setVariables sets the values in every component of the name.
func setVariables(
	components map[string]component,
	variables map[string]map[string]any,
) error {
	for name, values := range variables {
		err := setNamed(components, name, values)
		if err != nil {
			return err
		}
	}

	return nil
}

func setNamed(
	components map[string]component,
	name string,
	values map[string]any,
) error {
	found := false

	for _, one := range components {
		if one["name"] != name {
			continue
		}

		found = true

		err := one.set(values)
		if err != nil {
			return err
		}
	}

	if !found {
		return fmt.Errorf("%w: no component %s", ErrDeviceModel, name)
	}

	return nil
}

// set sets the Actual value of variables: the first attribute of each.
func (c component) set(values map[string]any) error {
	for _, name := range slices.Sorted(maps.Keys(values)) {
		attribute, found := c.actual(name)
		if !found {
			return fmt.Errorf("%w: %v has no variable %s",
				ErrDeviceModel, c["name"], name)
		}

		attribute["value"] = values[name]
	}

	return nil
}

// actual returns the first attribute of a variable. A file of another shape
// has none.
func (c component) actual(name string) (map[string]any, bool) {
	properties, isObject := c["properties"].(map[string]any)
	if !isObject {
		return nil, false
	}

	for _, property := range properties {
		variable, isObject := property.(map[string]any)
		if isObject && variable["variable_name"] == name {
			return first(variable["attributes"])
		}
	}

	return nil, false
}

// first returns the first object of a list.
func first(list any) (map[string]any, bool) {
	entries, isList := list.([]any)
	if !isList || len(entries) == none {
		return nil, false
	}

	entry, isObject := entries[firstAttribute].(map[string]any)

	return entry, isObject
}
