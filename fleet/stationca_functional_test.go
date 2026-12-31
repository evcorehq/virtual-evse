//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package fleet_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/internal/testcert"
	"github.com/evcorehq/virtual-evse/profile"
)

const rsaBits = 2048

func rsaKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, rsaBits)
	if err != nil {
		t.Fatal(err)
	}

	return key
}

// securePlan returns a plan with security profile 3.
func securePlan(t *testing.T, authority *testcert.CA) fleet.Plan {
	t.Helper()

	plan := testPlan(t, charge, once)
	plan.Profile.SecurityProfile = profile.SecurityProfileMTLS
	plan.Profile.CSMSURL = "wss://csms/"

	var err error

	plan.StationCA, err = fleet.ParseStationCA(authority.Certificate,
		authority.Key)
	if err != nil {
		t.Fatal(err)
	}

	return plan
}

// A CSMS checks the path, the owner and the serial number of a station.
func TestPlan_WithCertificate(t *testing.T) {
	t.Parallel()

	root := testcert.New(t, testcert.Plain)
	rsaRoot := testcert.WithKey(t, rsaKey(t), nil, testcert.Plain)

	for name, test := range map[string]struct{ root, authority *testcert.CA }{
		"ECDSA": {root, root},
		"RSA":   {rsaRoot, rsaRoot},
		"intermediate": {
			root, testcert.WithKey(t, rsaKey(t), root, testcert.Plain),
		},
	} {
		plan := securePlan(t, test.authority)

		err := plan.Validate()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		identities := plan.Identities()
		if keyOf(t, plan, identities[never], test.root) ==
			keyOf(t, plan, identities[once], test.root) {
			t.Errorf("%s: two stations share a key", name)
		}
	}
}

// keyOf checks the certificate of a station and returns its key.
func keyOf(
	t *testing.T, plan fleet.Plan, identity fleet.Identity, root *testcert.CA,
) string {
	t.Helper()

	prof, err := plan.WithCertificate(plan.ProfileOf(identity))
	if err != nil {
		t.Fatal(err)
	}

	checkCertificate(t, prof, root)

	return prof.CertificateKey
}

func checkCertificate(
	t *testing.T, prof profile.Profile, root *testcert.CA,
) {
	t.Helper()

	pair, err := tls.X509KeyPair([]byte(prof.Certificate),
		[]byte(prof.CertificateKey))
	if err != nil {
		t.Fatal(err)
	}

	roots, between := x509.NewCertPool(), x509.NewCertPool()
	roots.AppendCertsFromPEM([]byte(root.Certificate))
	between.AppendCertsFromPEM([]byte(prof.Certificate))

	//nolint:exhaustruct_v5 // the defaults
	_, err = pair.Leaf.Verify(x509.VerifyOptions{
		Roots: roots, Intermediates: between,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	})
	if err != nil {
		t.Error(err)
	}

	subject := pair.Leaf.Subject
	if subject.CommonName != prof.StationID ||
		strings.Join(subject.Organization, "") != testcert.Owner {
		t.Errorf("the subject of %s is %s", prof.StationID, subject)
	}
}

func TestParseStationCA_invalid(t *testing.T) {
	t.Parallel()

	good := testcert.New(t, testcert.Plain)

	for name, change := range map[string]func(*x509.Certificate){
		"no CA": func(c *x509.Certificate) { c.IsCA = false },
		"may not sign": func(c *x509.Certificate) {
			c.KeyUsage = x509.KeyUsageDigitalSignature
		},
		"no owner": func(c *x509.Certificate) { c.Subject.Organization = nil },
		"expired": func(c *x509.Certificate) {
			c.NotAfter = time.Now().Add(-time.Minute)
		},
		"not valid yet": func(c *x509.Certificate) {
			c.NotBefore = time.Now().Add(time.Hour)
		},
	} {
		bad := testcert.New(t, change)

		_, err := fleet.ParseStationCA(bad.Certificate, bad.Key)
		if !errors.Is(err, fleet.ErrInvalidCA) {
			t.Errorf("%s: got %v, want ErrInvalidCA", name, err)
		}
	}

	_, err := fleet.ParseStationCA(good.Certificate, "key")
	if !errors.Is(err, fleet.ErrInvalidCA) {
		t.Errorf("no key: got %v, want ErrInvalidCA", err)
	}
}

func TestPlan_wrongCertificates(t *testing.T) {
	t.Parallel()

	const tooLong = 23

	authority := testcert.New(t, testcert.Plain)
	secure := securePlan(t, authority)

	for name, change := range map[string]func(*fleet.Plan){
		"no station CA": func(p *fleet.Plan) { p.StationCA = nil },
		"one for all": func(p *fleet.Plan) {
			p.Profile.Certificate = authority.Certificate
			p.Profile.CertificateKey = authority.Key
		},
		"serial number": func(p *fleet.Plan) {
			p.Profile.StationID = strings.Repeat("a", tooLong)
		},
	} {
		plan := secure
		change(&plan)

		err := plan.Validate()
		if !errors.Is(err, fleet.ErrInvalidPlan) {
			t.Errorf("%s: got %v, want ErrInvalidPlan", name, err)
		}
	}
}
