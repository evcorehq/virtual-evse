//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package profile_test

import (
	"crypto/x509"
	"errors"
	"strings"
	"testing"

	"github.com/evcorehq/virtual-evse/internal/testcert"
	"github.com/evcorehq/virtual-evse/profile"
)

// The fields that the errors name.
const (
	wrongCertificate = "Certificate"
	wrongRoot        = "CSMSRootCA"
)

func TestValidate_certificates(t *testing.T) { //nolint:funlen // a table
	t.Parallel()

	root := testcert.New(t, testcert.Plain)
	other := testcert.New(t, testcert.Plain)
	client := testcert.New(t, func(c *x509.Certificate) {
		c.IsCA = false
		c.KeyUsage = x509.KeyUsageDigitalSignature
	})

	for name, test := range map[string]struct {
		security               int
		root, certificate, key string
		field                  string // of the error, or empty
	}{
		"nothing": {profile.SecurityProfileBasic, "", "", "", ""},
		"public authorities": {
			profile.SecurityProfileTLS, "", "", "", "",
		},
		"for later": {
			profile.SecurityProfileBasic, root.Certificate,
			client.Certificate, client.Key, "",
		},
		"two roots": {
			profile.SecurityProfileTLS,
			root.Certificate + "\n" + other.Certificate + "\n", "", "", "",
		},
		"profile 3": {
			profile.SecurityProfileMTLS, root.Certificate,
			client.Certificate, client.Key, "",
		},
		"profile 3 without": {
			profile.SecurityProfileMTLS, root.Certificate, "", "",
			wrongCertificate,
		},
		"no key": {
			profile.SecurityProfileBasic, "", client.Certificate, "",
			wrongCertificate,
		},
		"key of another": {
			profile.SecurityProfileBasic, "", client.Certificate, root.Key,
			wrongCertificate,
		},
		"root is a blank line": {
			profile.SecurityProfileTLS, " \n", "", "", wrongRoot,
		},
		"root is a path": {
			profile.SecurityProfileTLS, "ca.pem", "", "", wrongRoot,
		},
		"root is a key": {
			profile.SecurityProfileTLS, root.Key, "", "", wrongRoot,
		},
		"root is no authority": {
			profile.SecurityProfileTLS, client.Certificate, "", "",
			wrongRoot,
		},
		"broken root": {
			profile.SecurityProfileTLS, "-----BEGIN CERTIFICATE-----\n" +
				"AAAA\n-----END CERTIFICATE-----\n", "", "", wrongRoot,
		},
	} {
		prof := valid()
		prof.SecurityProfile = test.security
		prof.CSMSRootCA = test.root
		prof.Certificate = test.certificate
		prof.CertificateKey = test.key

		if test.security >= profile.SecurityProfileTLS {
			prof.CSMSURL = wssURL
		}

		wantField(t, name, prof.Validate(), test.field)
	}
}

// wantField checks that an error names the field. An empty one wants no error.
func wantField(t *testing.T, name string, err error, field string) {
	t.Helper()

	switch {
	case field == "" && err != nil:
		t.Errorf("%s: %v", name, err)
	case field != "" && (!errors.Is(err, profile.ErrInvalidProfile) ||
		!strings.Contains(err.Error(), field+":")):
		t.Errorf("%s: got %v, want an error of %s", name, err, field)
	default:
	}
}

func TestSerialNumber(t *testing.T) {
	t.Parallel()

	const longest = 25

	prof := valid()
	if got := prof.SerialNumber(); got != prof.StationID {
		t.Errorf("got %s, want %s", got, prof.StationID)
	}

	prof.StationID = strings.Repeat(letter, longestID)
	if got := prof.SerialNumber(); got != strings.Repeat(letter, longest) {
		t.Errorf("got %s, want %d characters", got, longest)
	}
}
