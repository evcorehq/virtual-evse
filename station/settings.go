// SPDX-License-Identifier: MIT

package station

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/evcorehq/virtual-evse/render"
)

// partSuffix marks a file that is not complete yet.
const partSuffix = ".part"

// forgetSettings removes the device model of the station when its settings are
// not those of the last start, because EVerest would go on with the old ones
// ([render.DeviceModelDB]). What the CSMS configured is gone then. The
// transactions, the charging profiles and the local list are in other
// databases, and stay.
func (s *Station) forgetSettings(files render.Files) error {
	isSame, err := s.hasSettings(files)
	if err != nil || isSame {
		return err
	}

	return errors.Join(
		s.remove(render.DeviceModelDB),
		// SQLite leaves these after a crash.
		s.remove(render.DeviceModelDB+"-journal"),
		s.remove(render.DeviceModelDB+"-wal"),
		s.remove(render.DeviceModelDB+"-shm"),
	)
}

// hasSettings reports whether the settings of the last start are those in
// files.
func (s *Station) hasSettings(files render.Files) (bool, error) {
	for _, name := range settingsFiles() {
		// The path is the station folder plus a constant file name.
		last, err := os.ReadFile( //nolint:gosec // see above
			filepath.Join(s.cfg.Dir, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, err //nolint:wrapcheck // the caller wraps it
		}

		if !bytes.Equal(last, files[name]) {
			return false, nil
		}
	}

	return true, nil
}

// settingsFiles returns the files with the OCPP settings of a station. It has
// the one of its OCPP version.
func settingsFiles() []string {
	return []string{render.OCPP16File, render.DeviceModelFile}
}

// removeSettings removes the settings of an earlier start that files does not
// replace: EVerest would also read those of another OCPP version.
func (s *Station) removeSettings(files render.Files) error {
	for _, name := range settingsFiles() {
		if _, isReplaced := files[name]; isReplaced {
			continue
		}

		err := s.remove(name)
		if err != nil {
			return err
		}
	}

	return nil
}

// replace writes a file of the station folder in one step. After a failed start
// the settings are still those of the last one, and hasSettings can trust them.
func (s *Station) replace(name string, data []byte) error {
	path := filepath.Join(s.cfg.Dir, name)

	err := os.WriteFile(path+partSuffix, data, fileMode)
	if err != nil {
		return err //nolint:wrapcheck // the caller wraps it
	}

	return os.Rename(path+partSuffix, path) //nolint:wrapcheck // see above
}

// remove removes a file of the station folder, if it is there.
func (s *Station) remove(name string) error {
	err := os.Remove(filepath.Join(s.cfg.Dir, name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err //nolint:wrapcheck // the caller wraps it
	}

	return nil
}
