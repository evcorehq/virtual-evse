// SPDX-License-Identifier: MIT

package station

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/evcorehq/virtual-evse/render"
)

// settingsFiles are the files with the OCPP settings of the profile. A
// station has the one of its OCPP version.
func settingsFiles() []string {
	return []string{render.OCPP16File, render.DeviceModelFile}
}

// writeFiles writes the rendered files. EVerest takes the OCPP settings from
// them only when it has no database of its own yet, and keeps in it what the
// CSMS changes later. So a station whose profile has other settings than at
// its last start loses that database, and an unchanged one keeps it.
func (s *Station) writeFiles() error {
	files, err := render.Render(s.cfg.Profile, s.cfg.everestDir())
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	err = os.MkdirAll(s.cfg.Dir, dirMode)
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	err = s.dropOldSettings(files)
	if err != nil {
		return err
	}

	for name, data := range files {
		err = os.WriteFile(s.file(name), data, fileMode)
		if err != nil {
			return fmt.Errorf(wrapStation, err)
		}
	}

	return nil
}

// dropOldSettings removes the databases with the settings of another profile.
func (s *Station) dropOldSettings(files render.Files) error {
	hasChanged, err := s.hasNewSettings(files)
	if err != nil || !hasChanged {
		return err
	}

	// The databases go first. After a crash in between, the settings are
	// still other ones.
	return s.remove(append(render.SettingsDatabases(), settingsFiles()...))
}

// hasNewSettings reports whether the settings files in the station folder
// differ from the rendered ones, or are not there.
func (s *Station) hasNewSettings(files render.Files) (bool, error) {
	for _, name := range settingsFiles() {
		old, err := os.ReadFile(s.file(name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, fmt.Errorf(wrapStation, err)
		}

		want, isWanted := files[name]
		if isWanted != (err == nil) || !bytes.Equal(old, want) {
			return true, nil
		}
	}

	return false, nil
}

// remove removes files of the station folder, if they are there.
func (s *Station) remove(names []string) error {
	for _, name := range names {
		err := os.Remove(s.file(name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf(wrapStation, err)
		}
	}

	return nil
}

// file returns the path of a file in the station folder.
func (s *Station) file(name string) string {
	return filepath.Join(s.cfg.Dir, name)
}
