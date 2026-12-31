//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package station_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/station"
)

const (
	settingsMode = 0o600
	folderMode   = 0o700
	database     = "device_model_storage.db"
)

// EVerest reads the profile only while it has no database. So another
// profile must take effect, and the same one must keep what the CSMS set.
func TestStart_settings(t *testing.T) {
	t.Parallel()

	runtime := newRuntime(nil)
	cfg := testConfig(t, runtime, nil)
	cfg.Dial = func(context.Context) (station.Bus, error) {
		return newFakeBus(readyModules()...), nil
	}

	path := filepath.Join(cfg.Dir, database)

	for _, step := range []struct {
		name   string
		change func(*profile.Profile)
		keeps  bool
	}{
		{"first start", func(*profile.Profile) {}, false},
		{"same profile", func(*profile.Profile) {}, true},
		{"other address", func(p *profile.Profile) {
			p.CSMSURL = "ws://localhost:9000/"
		}, false},
		{"same address again", func(*profile.Profile) {}, true},
		{"other version", func(p *profile.Profile) {
			p.OCPPVersion = profile.OCPP21
		}, false},
		{"first version", func(p *profile.Profile) {
			p.OCPPVersion = profile.OCPP16
		}, false},
	} {
		step.change(&cfg.Profile)

		if kept := runOnce(t, cfg, path); kept != step.keeps {
			t.Errorf("%s: keeps the database: %t", step.name, kept)
		}
	}
}

// runOnce starts and stops a station. It reports whether the start kept the
// database, and makes one as EVerest does. A reboot must keep it.
func runOnce(t *testing.T, cfg station.Config, path string) bool {
	t.Helper()

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	_, missing := os.Stat(path)

	err = errors.Join(
		os.WriteFile(path, []byte("settings"), settingsMode),
		vevse.Reboot(t.Context()),
		vevse.Stop(t.Context()))
	if err != nil {
		t.Fatal(err)
	}

	_, err = os.Stat(path)
	if err != nil {
		t.Errorf("after a reboot: %v", err)
	}

	return missing == nil
}

func TestStart_settingsUnreadable(t *testing.T) {
	t.Parallel()

	cfg := testConfig(t, newRuntime(nil), newFakeBus(readyModules()...))

	err := os.MkdirAll(filepath.Join(cfg.Dir, "ocpp16.json", "x"),
		folderMode)
	if err != nil {
		t.Fatal(err)
	}

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err == nil {
		t.Error("starts without its settings")
	}
}
