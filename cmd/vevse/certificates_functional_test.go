//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/evcorehq/virtual-evse/vevseapi"
)

const (
	rootText = "root"
	caText   = "certificate of the CA"
	keyText  = "key of the CA"
)

// smallFile is the start of a config file.
const smallFile = "profile: {stationId: cp}\n"

// pemFiles writes files into the folder of a config file.
func pemFiles(t *testing.T, config string) {
	t.Helper()

	for name, text := range map[string]string{
		"empty.pem": "", "root.pem": rootText,
		"ca.pem": caText, "ca.key": keyText,
	} {
		err := os.WriteFile(filepath.Join(filepath.Dir(config), name),
			[]byte(text), fileMode)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestConfig_certificates(t *testing.T) {
	t.Parallel()

	path := configFile(t, smallFile+
		"csms-root-ca: root.pem\nstation-ca: ca.pem\n"+
		"station-ca-key: ca.key\n")
	pemFiles(t, path)

	got, err := planOf(t, argConfig, path)
	if err != nil {
		t.Fatal(err)
	}

	if got.GetProfile().GetCsmsRootCa() != rootText ||
		got.GetStationCa().GetCertificate() != caText ||
		got.GetStationCa().GetKey() != keyText {
		t.Errorf("got %v", got)
	}
}

func TestConfig_enrol(t *testing.T) {
	t.Parallel()

	const adapter, csms = "http://localhost:8100", "wss://csms:8443"

	path := configFile(t, smallFile+
		"enrol: "+adapter+"\nenrol-csms-url: "+csms+"\n")

	got, err := planOf(t, argConfig, path)
	if err != nil {
		t.Fatal(err)
	}

	enrolment := got.GetEnrolment()
	if enrolment.GetAdapterUrl() != adapter || enrolment.GetCsmsUrl() != csms {
		t.Errorf("got the enrolment %v", enrolment)
	}
}

func TestConfig_wrongCertificates(t *testing.T) {
	t.Parallel()

	for name, text := range map[string]string{
		"no key":  "station-ca: ca.pem",
		"no CA":   "station-ca-key: ca.key",
		"no file": "csms-root-ca: missing.pem",
		"empty":   "csms-root-ca: empty.pem",
	} {
		path := configFile(t, smallFile+text+"\n")
		pemFiles(t, path)

		_, err := planOf(t, argConfig, path)
		if !errors.Is(err, errUsage) {
			t.Errorf("%s: got %v, want errUsage", name, err)
		}
	}
}

func TestCertificateFlags(t *testing.T) {
	t.Parallel()

	path := configFile(t, "")
	pemFiles(t, path)

	place := func(name string) string {
		return filepath.Join(filepath.Dir(path), name)
	}

	files := certificateFlags{
		root: "", certificate: place("ca.pem"), key: place("ca.key"),
	}
	prof := new(vevseapi.Profile)
	prof.CsmsRootCa = rootText

	err := files.read(prof)
	if err != nil {
		t.Fatal(err)
	}

	if prof.GetCsmsRootCa() != rootText || prof.GetCertificate() != caText ||
		prof.GetCertificateKey() != keyText {
		t.Errorf("got %v", prof)
	}

	files.root = place("missing.pem")

	err = files.read(prof)
	if !errors.Is(err, errUsage) {
		t.Errorf("got %v, want errUsage", err)
	}
}
