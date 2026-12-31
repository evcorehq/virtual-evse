//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package station_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/evcorehq/virtual-evse/internal/testcert"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/render"
	"github.com/evcorehq/virtual-evse/station"
)

// freshBus is the bus of an EVerest that has just started.
//
//nolint:ireturn // station.Config.Dial returns it
func freshBus(context.Context) (station.Bus, error) {
	return newFakeBus(readyModules()...), nil
}

// The CSMS can install certificates. They stay until the profile has others.
func TestStart_certificates(t *testing.T) {
	t.Parallel()

	root := testcert.New(t, testcert.Plain)
	client := testcert.New(t, testcert.Plain)

	cfg := testConfig(t, newRuntime(nil), nil)
	cfg.Dial = freshBus

	const installed = "installed by the CSMS"

	for _, step := range []struct {
		name   string
		change func(*profile.Profile)
		root   string // empty for none
		kept   string // of what the CSMS installed
	}{
		{"none", func(*profile.Profile) {}, "", ""},
		{"still none", func(*profile.Profile) {}, "", installed},
		{"both", func(p *profile.Profile) {
			p.CSMSRootCA = root.Certificate
			p.Certificate = client.Certificate
			p.CertificateKey = client.Key
		}, root.Certificate, ""},
		{"same again", func(*profile.Profile) {}, root.Certificate, installed},
		{"root only", func(p *profile.Profile) {
			p.Certificate, p.CertificateKey = "", ""
		}, root.Certificate, ""},
		{"a client", func(p *profile.Profile) {
			p.CSMSRootCA = ""
			p.Certificate, p.CertificateKey = client.Certificate, client.Key
		}, "", ""},
		{"the same as root", func(p *profile.Profile) {
			p.CSMSRootCA = client.Certificate
			p.Certificate, p.CertificateKey = "", ""
		}, client.Certificate, ""},
	} {
		step.change(&cfg.Profile)

		extra := filepath.Join(cfg.Dir, render.CertificateDir, "csms.pem")

		startOnce(t, cfg, func() {
			wantFile(t, step.name, extra, step.kept)
			wantFile(t, step.name, filepath.Join(cfg.Dir,
				render.CSMSRootFile), step.root)

			folder := filepath.Join(cfg.Dir, render.CertificateDir)
			wantFile(t, step.name, filepath.Join(folder, "profile.pem"),
				cfg.Profile.Certificate)
			wantFile(t, step.name, filepath.Join(folder, "profile.key"),
				cfg.Profile.CertificateKey)

			err := os.WriteFile(extra, []byte(installed), ownFileMode)
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// startOnce starts a station, checks it and stops it.
func startOnce(t *testing.T, cfg station.Config, check func()) {
	t.Helper()

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	check()

	err = vevse.Stop(t.Context())
	if err != nil {
		t.Fatal(err)
	}
}

// wantFile checks the content of a file. An empty one must not be there.
func wantFile(t *testing.T, name, path, want string) {
	t.Helper()

	got, err := os.ReadFile(path) //nolint:gosec // of this test
	if want == "" {
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: %s has %q, %v, want no file", name, path, got, err)
		}

		return
	}

	if err != nil || string(got) != want {
		t.Errorf("%s: %s has %q, %v", name, path, got, err)
	}
}
