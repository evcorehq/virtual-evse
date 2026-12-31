//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package fleet_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"time"

	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/profile"
)

// makeCA returns the certificate of a CA and its key, as their files hold them.
//
//nolint:revive // confusing-results: the comment says which is which
func makeCA() (string, string) {
	//nolint:exhaustruct_v5 // the rest has no meaning here
	template := &x509.Certificate{
		//nolint:exhaustruct_v5 // no other name
		Subject:  pkix.Name{Organization: []string{"Example Charging"}},
		NotAfter: time.Now().Add(time.Hour),
		IsCA:     true, BasicConstraintsValid: true,
	}

	signer, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", ""
	}

	signed, err := x509.CreateCertificate(rand.Reader, template, template,
		signer.Public(), signer)
	if err != nil {
		return "", ""
	}

	private, err := x509.MarshalPKCS8PrivateKey(signer)
	if err != nil {
		return "", ""
	}

	return string(pem.EncodeToMemory(&pem.Block{
			Type: "CERTIFICATE", Headers: nil, Bytes: signed,
		})), string(pem.EncodeToMemory(&pem.Block{
			Type: "PRIVATE KEY", Headers: nil, Bytes: private,
		}))
}

// Each station of a fleet gets a certificate of its own.
func ExampleParseStationCA() {
	authority, err := fleet.ParseStationCA(makeCA())
	if err != nil {
		fmt.Println(err)

		return
	}

	//nolint:exhaustruct_v5 // WithCertificate needs no more
	plan := fleet.Plan{StationCA: authority}

	//nolint:exhaustruct_v5 // see above
	prof, err := plan.WithCertificate(profile.Profile{StationID: "cp001"})
	if err != nil {
		fmt.Println(err)

		return
	}

	pair, err := tls.X509KeyPair([]byte(prof.Certificate),
		[]byte(prof.CertificateKey))
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(pair.Leaf.Subject)
	// Output: CN=cp001,O=Example Charging
}
